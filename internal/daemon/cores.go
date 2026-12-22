package daemon

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/chenhg5/linker/internal/api"
	"github.com/chenhg5/linker/internal/core"
	"github.com/chenhg5/linker/internal/profile"
)

// The profile selects the core. Config.Core supplies sing-box (optionally
// through the Helper); Config.Cores supplies the optional engines.

// activeCore is the core running (or next to run) now. Safe without
// s.mu; a switch replaces it under coreMu.
func (s *Service) activeCore() core.Core {
	s.coreMu.RLock()
	defer s.coreMu.RUnlock()
	return s.core
}

// setActiveCore replaces the active core. Callers hold s.mu (or the
// Service is not shared yet).
func (s *Service) setActiveCore(c core.Core, name string) {
	s.coreMu.Lock()
	s.core, s.coreName = c, name
	s.coreMu.Unlock()
}

// coreFor returns the instance for name, creating it on first use.
// Callers hold s.mu (New calls it before the Service is shared).
func (s *Service) coreFor(name string) (core.Core, error) {
	if c, ok := s.cores[name]; ok {
		return availableCore(c, name)
	}
	factory, ok := s.coreFactories[name]
	if !ok || factory == nil {
		return nil, errorf(api.CodeUnsupported, "this build has no "+name+" core; switch back with `linker core switch --core sing-box`",
			"core %q is not available in this build", name)
	}
	c := factory()
	if c == nil {
		return nil, errorf(api.CodeUnsupported, "", "core %q is not available in this build", name)
	}
	if _, err := availableCore(c, name); err != nil {
		return nil, err
	}
	if ls, ok := c.(core.LogSource); ok {
		ls.SetLogSink(s.coreLogSink)
	}
	s.cores[name] = c
	return c, nil
}

// Optional external engines can explain why they cannot run without starting.
func availableCore(c core.Core, name string) (core.Core, error) {
	if a, ok := c.(interface{ Available() error }); ok {
		if err := a.Available(); err != nil {
			return nil, errorf(api.CodeUnsupported, "install the core companion or choose another core", "core %q is unavailable: %v", name, err)
		}
	}
	return c, nil
}

// activateCore makes name's core the active one, stopping the previous
// core first when it runs. It does not start the new core. Callers hold
// s.mu.
func (s *Service) activateCore(name string) error {
	if name == s.coreName {
		return nil
	}
	next, err := s.coreFor(name)
	if err != nil {
		return err
	}
	if s.activeCore().Running() {
		s.captureSelection()
		if err := s.activeCore().Stop(); err != nil {
			return errorf(api.CodeInternal, "", "stopping the %s core to switch to %s: %v", s.coreName, name, err)
		}
	}
	s.setActiveCore(next, name)
	s.event("core", "proxy core switched to %s", name)
	return nil
}

// Cores is GET /v1/core: the selectable cores and which is current.
func (s *Service) Cores() api.CoreList {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := api.CoreList{Current: s.prof.CoreName()}
	for _, name := range profile.CoreNames {
		info := api.CoreInfo{Name: name, Selected: name == out.Current,
			Running: name == s.coreName && s.activeCore().Running(), Available: true}
		c, err := s.coreFor(name)
		switch {
		case err != nil:
			info.Available, info.Detail = false, err.Error()
		default:
			info.Version = c.Version()
		}
		out.Cores = append(out.Cores, info)
	}
	return out
}

// SwitchCore is POST /v1/core/switch: it selects a core in the profile
// and, when the core is running, restarts on the new one. If the new
// core fails to start, the previous core is started again and the
// profile keeps selecting it (rollback).
func (s *Service) SwitchCore(req api.CoreSwitchRequest) (api.Change, error) {
	if !slices.Contains(profile.CoreNames, req.Core) {
		return api.Change{}, errorf(api.CodeBadRequest, "pass --core with one of: "+strings.Join(profile.CoreNames, ", "), "unknown core %q", req.Core)
	}
	s.mu.Lock()
	p := s.prof.Clone()
	s.mu.Unlock()
	p.Core = req.Core
	if req.Core == profile.CoreSingBox {
		p.Core = "" // the default, written as absent
	}
	return s.apply(p, req.DryRun, sum(api.SumCoreSwitched, "proxy core: %s", "core", req.Core))
}

// rollbackCoreSwitch undoes a failed core switch: the previous profile
// is saved again and its core restarted, so a broken new core never
// leaves the person without a proxy. Callers hold s.mu.
func (s *Service) rollbackCoreSwitch(prevProf *profile.Profile, prevCoreName string, cause error) error {
	s.event("core", "switching to the %s core failed (%v); rolling back to %s", s.prof.CoreName(), cause, prevCoreName)
	if err := prevProf.Save(s.profilePath()); err != nil {
		return errorf(api.CodeInternal, "", "core switch failed (%v) and restoring the previous profile failed too: %v", cause, err)
	}
	s.prof, s.rev = prevProf, revision(prevProf)
	s.updateLogSecrets()
	s.gatewayOn.Store(prevProf.GatewayOn())
	if err := s.activateCore(prevCoreName); err != nil {
		return errorf(api.CodeUnavailable, "run `linker core start` to retry", "core switch failed (%v); rolling back: %v", cause, err)
	}
	_, _, cfg, err := s.build(prevProf)
	if err == nil {
		err = s.pickCore(prevProf)
	}
	if err == nil {
		err = s.startCore(cfg)
	}
	if err != nil {
		s.lastErr = err.Error()
		return errorf(api.CodeUnavailable, "run `linker core start` to retry", "core switch failed (%v); restarting the %s core failed too: %v", cause, prevCoreName, err)
	}
	s.reselect()
	s.lastErr = cause.Error()
	return actFirst(errorf(api.CodeUnavailable,
		"the previous core is running again; fix the cause, then switch again with `linker core switch`",
		"switching cores failed and was rolled back: %v", cause))
}

// selectionWarnings names wanted select-group members the running
// core does not have (Concord skips unsupported nodes), so a switch
// that lands on a different node than the person picked says why
// instead of silently reselecting. Callers hold s.mu.
func (s *Service) selectionWarnings() []string {
	if len(s.wantSel) == 0 || !s.activeCore().Running() {
		return nil
	}
	groups, err := s.activeCore().Groups()
	if err != nil {
		return nil
	}
	byName := map[string]core.GroupState{}
	for _, g := range groups {
		byName[g.Name] = g
	}
	var out []string
	for _, name := range slices.Sorted(maps.Keys(s.wantSel)) {
		member := s.wantSel[name]
		g, ok := byName[name]
		if !ok || member == "" || slices.Contains(g.Members, member) {
			continue
		}
		out = append(out, fmt.Sprintf("selected node %q is not available in group %q on the %s core; %q is used instead", member, name, s.coreName, g.Selected))
	}
	for _, warning := range out {
		if !slices.Contains(s.warnings, warning) {
			s.warnings = append(s.warnings, warning)
		}
	}
	return out
}
