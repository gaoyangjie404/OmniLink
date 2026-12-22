package daemon

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/chenhg5/linker/internal/api"
	"github.com/chenhg5/linker/internal/core"
)

// namedCore is a fake proxy core for core-switching tests.
type namedCore struct {
	nopCore
	name     string
	on       bool
	startErr error
	lastCfg  []byte
}

func (c *namedCore) Name() string    { return c.name }
func (c *namedCore) Version() string { return "test" }
func (c *namedCore) Check([]byte) error {
	return nil
}
func (c *namedCore) Start(cfg []byte) error {
	if c.startErr != nil {
		return c.startErr
	}
	c.on, c.lastCfg = true, cfg
	return nil
}
func (c *namedCore) Stop() error   { c.on = false; return nil }
func (c *namedCore) Running() bool { return c.on }
func (c *namedCore) Groups() ([]core.GroupState, error) {
	return nil, nil
}
func (c *namedCore) Select(string, string) error { return nil }

func TestSwitchCoreAndRollback(t *testing.T) {
	sing := &namedCore{name: "sing-box"}
	mihomo := &namedCore{name: "mihomo"}
	s, err := New(Config{Home: t.TempDir(), Core: sing, SystemProxy: nopProxy{},
		Cores: map[string]func() core.Core{"mihomo": func() core.Core { return mihomo }}})
	if err != nil {
		t.Fatal(err)
	}
	if list := s.Cores(); list.Current != "sing-box" || len(list.Cores) != 4 {
		t.Fatalf("cores = %+v", list)
	}
	if _, err := s.Start(api.StartRequest{}); err != nil {
		t.Fatal(err)
	}
	if !sing.on {
		t.Fatal("sing-box should be running")
	}
	// Switch to mihomo while running: old stops, new starts on YAML.
	if _, err := s.SwitchCore(api.CoreSwitchRequest{Core: "mihomo"}); err != nil {
		t.Fatal(err)
	}
	if sing.on || !mihomo.on {
		t.Fatalf("after switch sing=%v mihomo=%v", sing.on, mihomo.on)
	}
	if !strings.Contains(string(mihomo.lastCfg), "external-controller:") {
		t.Fatalf("mihomo config is not the YAML config:\n%s", mihomo.lastCfg)
	}
	if s.prof.CoreName() != "mihomo" || s.Cores().Current != "mihomo" {
		t.Fatalf("profile core = %q", s.prof.Core)
	}
	// A failing switch back rolls back: mihomo keeps running and the
	// profile keeps selecting it.
	sing.startErr = errors.New("boom")
	if _, err := s.SwitchCore(api.CoreSwitchRequest{Core: "sing-box"}); err == nil {
		t.Fatal("switch to a failing core: want an error")
	}
	if !mihomo.on || sing.on {
		t.Fatalf("after rollback sing=%v mihomo=%v, want mihomo running", sing.on, mihomo.on)
	}
	if s.prof.CoreName() != "mihomo" {
		t.Fatalf("after rollback profile core = %q, want mihomo", s.prof.Core)
	}
	// Dry run validates without saving.
	sing.startErr = nil
	ch, err := s.SwitchCore(api.CoreSwitchRequest{Core: "sing-box", DryRun: true})
	if err != nil || !ch.DryRun {
		t.Fatalf("dry run = %+v, %v", ch, err)
	}
	if s.prof.CoreName() != "mihomo" || !mihomo.on {
		t.Fatal("dry run changed the running core")
	}
	// Unknown core is refused.
	if _, err := s.SwitchCore(api.CoreSwitchRequest{Core: "unknown"}); err == nil {
		t.Fatal("unknown core: want an error")
	}
}

func TestXrayListedAndSwitchesOrRollsBack(t *testing.T) {
	sing := &namedCore{name: "sing-box"}
	mih := &namedCore{name: "mihomo"}
	x := &namedCore{name: "xray", startErr: errors.New("xray start failed")}
	s, err := New(Config{Home: t.TempDir(), Core: sing, SystemProxy: nopProxy{}, Cores: map[string]func() core.Core{
		"mihomo": func() core.Core { return mih }, "xray": func() core.Core { return x },
	}})
	if err != nil {
		t.Fatal(err)
	}
	if list := s.Cores(); len(list.Cores) != 4 || list.Cores[2].Name != "xray" || !list.Cores[2].Available || list.Cores[3].Name != "concord" || list.Cores[3].Available {
		t.Fatalf("cores=%+v", list)
	}
	if _, err = s.Start(api.StartRequest{}); err != nil {
		t.Fatal(err)
	}
	if _, err = s.SwitchCore(api.CoreSwitchRequest{Core: "xray"}); err == nil || !strings.Contains(err.Error(), "rolled back") {
		t.Fatalf("expected a rollback, got %v", err)
	}
	if !sing.on || x.on || s.Cores().Current != "sing-box" {
		t.Fatal("failed switch did not restore sing-box")
	}
	x.startErr = nil
	if _, err = s.SwitchCore(api.CoreSwitchRequest{Core: "xray"}); err != nil {
		t.Fatal(err)
	}
	if sing.on || !x.on || s.Cores().Current != "xray" || !json.Valid(x.lastCfg) {
		t.Fatal("Xray did not start with valid JSON")
	}
	if _, err = s.SwitchCore(api.CoreSwitchRequest{Core: "mihomo"}); err != nil {
		t.Fatal(err)
	}
	if x.on || !mih.on || s.Cores().Current != "mihomo" {
		t.Fatal("could not switch from Xray to Mihomo")
	}
}

func TestXrayUnavailableIsListedWithDetail(t *testing.T) {
	s, err := New(Config{Home: t.TempDir(), Core: &namedCore{name: "sing-box"}, SystemProxy: nopProxy{}, Cores: map[string]func() core.Core{
		"xray": func() core.Core { return &unavailableXray{namedCore: namedCore{name: "xray"}} },
	}})
	if err != nil {
		t.Fatal(err)
	}
	l := s.Cores()
	if len(l.Cores) != 4 || l.Cores[2].Available || !strings.Contains(l.Cores[2].Detail, "test Xray companion missing") {
		t.Fatalf("cores=%+v", l)
	}
}

type unavailableXray struct{ namedCore }

func (*unavailableXray) Available() error { return errors.New("test Xray companion missing") }

// warnerCore is a Concord-shaped fake: it skips a node and says so.
type warnerCore struct {
	namedCore
	warnings []string
}

func (c *warnerCore) Warnings() []string          { return c.warnings }
func (c *warnerCore) Select(string, string) error { return nil }
func (c *warnerCore) Groups() ([]core.GroupState, error) {
	return []core.GroupState{{Name: "Proxy", Type: "select", Members: []string{"DIRECT"}, Selected: "DIRECT"}}, nil
}

func TestConcordSwitchWarningsAndTUN(t *testing.T) {
	sing := &namedCore{name: "sing-box"}
	conc := &warnerCore{namedCore: namedCore{name: "concord"},
		warnings: []string{"Concord: node \"node-weird\" was skipped by the Concord core"}}
	s, err := New(Config{Home: t.TempDir(), Core: sing, SystemProxy: nopProxy{}, Cores: map[string]func() core.Core{
		"concord": func() core.Core { return conc },
	}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Start(api.StartRequest{}); err != nil {
		t.Fatal(err)
	}
	ch, err := s.SwitchCore(api.CoreSwitchRequest{Core: "concord"})
	if err != nil {
		t.Fatal(err)
	}
	if sing.on || !conc.on || s.Cores().Current != "concord" {
		t.Fatal("Concord did not take over")
	}
	// The config handed over is Clash YAML with a controller.
	if !strings.Contains(string(conc.lastCfg), "external-controller:") || strings.Contains(string(conc.lastCfg), "geodata-mode") {
		t.Fatalf("concord config:\n%s", conc.lastCfg)
	}
	// Skipped-node warnings reach the switch result and the status.
	found := false
	for _, w := range ch.Warnings {
		if strings.Contains(w, "node-weird") {
			found = true
		}
	}
	if !found {
		t.Fatalf("switch warnings = %v", ch.Warnings)
	}
	found = false
	for _, w := range s.Status().Warnings {
		if strings.Contains(w, "node-weird") {
			found = true
		}
	}
	if !found {
		t.Fatalf("status warnings = %v", s.Status().Warnings)
	}
	// Enhanced mode is refused under Concord, with a reason.
	if _, err := s.SetTUN(api.TUNRequest{Enabled: true}); err == nil || !strings.Contains(err.Error(), "Concord") {
		t.Fatalf("SetTUN under concord = %v", err)
	}
	// A profile that still asks for TUN compiles without it.
	p := s.prof.Clone()
	p.TUN = true
	if eff := s.effectiveProfile(p); eff.TUN {
		t.Fatal("effectiveProfile kept TUN for concord")
	}
	if s.tunNeedsAdmin(p) {
		t.Fatal("tunNeedsAdmin true for concord")
	}
	// Switching back works.
	if _, err := s.SwitchCore(api.CoreSwitchRequest{Core: "sing-box"}); err != nil {
		t.Fatal(err)
	}
	if conc.on || !sing.on {
		t.Fatal("switch back to sing-box failed")
	}
}
