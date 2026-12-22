package daemon

import (
	"github.com/chenhg5/linker/internal/api"
	"github.com/chenhg5/linker/internal/overridecfg"
	"github.com/chenhg5/linker/internal/profile"
)

// OverrideConfig is the Merge/Script override state for the UI.
type OverrideConfig struct {
	GlobalMerge    string            `json:"global_merge"`
	GlobalMergeOn  bool              `json:"global_merge_on"`
	GlobalScript   string            `json:"global_script"`
	GlobalScriptOn bool              `json:"global_script_on"`
	Subscriptions  []SubOverride     `json:"subscriptions"`
	CustomRules    []string          `json:"custom_rules"`
	RuleSets       []profile.RuleSet `json:"rule_sets"`
}

type SubOverride struct {
	Name     string `json:"name"`
	Merge    string `json:"merge"`
	MergeOn  bool   `json:"merge_on"`
	Script   string `json:"script"`
	ScriptOn bool   `json:"script_on"`
}

func on(p *bool) bool    { return p == nil || *p }
func boolp(b bool) *bool { return &b }

// overrideEntries lists enabled overrides: global first, then each
// subscription's (subscription level wins by running later).
func overrideEntries(p *profile.Profile) []overridecfg.Entry {
	var out []overridecfg.Entry
	if on(p.MergeOverrideOn) && p.MergeOverride != "" {
		out = append(out, overridecfg.Entry{Name: "global merge", Merge: p.MergeOverride})
	}
	if on(p.ScriptOverrideOn) && p.ScriptOverride != "" {
		out = append(out, overridecfg.Entry{Name: "global script", Script: p.ScriptOverride})
	}
	for _, s := range p.Subscriptions {
		if p.ActiveSubscription != "" && s.Name != p.ActiveSubscription {
			continue // only the active subscription's overrides apply
		}
		if on(s.MergeOverrideOn) && s.MergeOverride != "" {
			out = append(out, overridecfg.Entry{Name: "subscription " + s.Name + " merge", Merge: s.MergeOverride})
		}
		if on(s.ScriptOverrideOn) && s.ScriptOverride != "" {
			out = append(out, overridecfg.Entry{Name: "subscription " + s.Name + " script", Script: s.ScriptOverride})
		}
	}
	return out
}

func (s *Service) GetOverrideConfig() OverrideConfig {
	s.mu.Lock()
	defer s.mu.Unlock()
	p := s.prof
	out := OverrideConfig{
		GlobalMerge: p.MergeOverride, GlobalMergeOn: on(p.MergeOverrideOn),
		GlobalScript: p.ScriptOverride, GlobalScriptOn: on(p.ScriptOverrideOn),
		Subscriptions: []SubOverride{},
		CustomRules:   p.CustomRules, RuleSets: p.RuleSets,
	}
	if out.CustomRules == nil {
		out.CustomRules = []string{}
	}
	if out.RuleSets == nil {
		out.RuleSets = []profile.RuleSet{}
	}
	for _, sub := range p.Subscriptions {
		out.Subscriptions = append(out.Subscriptions, SubOverride{
			Name: sub.Name, Merge: sub.MergeOverride, MergeOn: on(sub.MergeOverrideOn),
			Script: sub.ScriptOverride, ScriptOn: on(sub.ScriptOverrideOn),
		})
	}
	return out
}

// PutOverrideConfig validates and saves overrides, custom rules and
// rule sets, then applies the profile.
func (s *Service) PutOverrideConfig(req OverrideConfig) (api.Change, error) {
	if err := overridecfg.ValidateMerge(req.GlobalMerge); err != nil {
		return api.Change{}, errorf(api.CodeInvalid, "", "global merge: %v", err)
	}
	if err := overridecfg.ValidateScript(req.GlobalScript); err != nil {
		return api.Change{}, errorf(api.CodeInvalid, "", "global script: %v", err)
	}
	for _, sub := range req.Subscriptions {
		if err := overridecfg.ValidateMerge(sub.Merge); err != nil {
			return api.Change{}, errorf(api.CodeInvalid, "", "subscription %s merge: %v", sub.Name, err)
		}
		if err := overridecfg.ValidateScript(sub.Script); err != nil {
			return api.Change{}, errorf(api.CodeInvalid, "", "subscription %s script: %v", sub.Name, err)
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	p := s.prof.Clone()
	p.MergeOverride, p.MergeOverrideOn = req.GlobalMerge, boolp(req.GlobalMergeOn)
	p.ScriptOverride, p.ScriptOverrideOn = req.GlobalScript, boolp(req.GlobalScriptOn)
	p.CustomRules = req.CustomRules
	if req.RuleSets != nil {
		p.RuleSets = req.RuleSets
	}
	byName := map[string]SubOverride{}
	for _, sub := range req.Subscriptions {
		byName[sub.Name] = sub
	}
	for i := range p.Subscriptions {
		if sub, ok := byName[p.Subscriptions[i].Name]; ok {
			p.Subscriptions[i].MergeOverride, p.Subscriptions[i].MergeOverrideOn = sub.Merge, boolp(sub.MergeOn)
			p.Subscriptions[i].ScriptOverride, p.Subscriptions[i].ScriptOverrideOn = sub.Script, boolp(sub.ScriptOn)
		}
	}
	return s.applyConfig(p, false, sum(api.SumProfileReplaced, "overrides updated"), "before overrides update")
}
