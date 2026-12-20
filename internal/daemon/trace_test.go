package daemon

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/chenhg5/linker/internal/api"
	"github.com/chenhg5/linker/internal/core"
	"github.com/chenhg5/linker/internal/route"
)

func TestParseTraceHost(t *testing.T) {
	for _, c := range []struct {
		in     api.TraceRequest
		host   string
		port   int
		scheme string
	}{
		{api.TraceRequest{Host: "chatgpt.com"}, "chatgpt.com", 443, "https"},
		{api.TraceRequest{Host: "https://www.youtube.com/watch?v=x"}, "www.youtube.com", 443, "https"},
		{api.TraceRequest{Host: "http://example.com/a"}, "example.com", 80, "http"},
		{api.TraceRequest{Host: "example.com:8443"}, "example.com", 8443, "https"},
		{api.TraceRequest{Host: "203.0.113.8", Port: 53}, "203.0.113.8", 53, "https"},
		{api.TraceRequest{Host: "[2001:db8::1]:443"}, "2001:db8::1", 443, "https"},
	} {
		host, port, scheme, err := parseTraceHost(c.in)
		if err != nil || host != c.host || port != c.port || scheme != c.scheme {
			t.Fatalf("%+v -> %q %d %q %v", c.in, host, port, scheme, err)
		}
	}
	for _, bad := range []string{"", "  ", "ftp://example.com", "exa mple.com"} {
		if _, _, _, err := parseTraceHost(api.TraceRequest{Host: bad}); err == nil {
			t.Fatalf("%q accepted", bad)
		}
	}
}

func TestDNSLeakRisk(t *testing.T) {
	for _, c := range []struct {
		step, server string
		fake, want   bool
	}{
		{route.DNSStepFakeIP, "fake-ip", true, false},
		{route.DNSStepFinal, "remote", false, false},
		{route.DNSStepFinal, "direct", false, true},
		{route.DNSStepDirect, "direct", false, true},
		{route.DNSStepLocal, "direct", false, true},
		{route.DNSStepHosts, "hosts", false, false},
		{route.DNSStepPolicy, "https://dns.example/dns-query", false, false},
	} {
		d := &api.DNSQueryResult{DNSExplanation: route.DNSExplanation{Step: c.step, Server: c.server, FakeIP: c.fake}}
		if got := dnsLeakRisk(d); got != c.want {
			t.Fatalf("%s/%s fake=%v: %v, want %v", c.step, c.server, c.fake, got, c.want)
		}
	}
}

// With the core off, Trace still explains the route and the DNS plan,
// and says the probe did not run instead of inventing timings.
func TestTraceCoreOff(t *testing.T) {
	home := t.TempDir()
	s, err := New(Config{Home: home, Core: nopCore{}, SystemProxy: nopProxy{}})
	if err != nil {
		t.Fatal(err)
	}
	out, err := s.Trace(context.Background(), api.TraceRequest{Host: "chatgpt.com"})
	if err != nil {
		t.Fatal(err)
	}
	if out.Verdict != "off" || out.Probe != nil || out.Running {
		t.Fatalf("verdict %q probe %+v running %v", out.Verdict, out.Probe, out.Running)
	}
	if out.Host != "chatgpt.com" || out.Port != 443 || out.Via == "" {
		t.Fatalf("out %+v", out)
	}
	if out.DNS == nil || out.DNS.Step == "" {
		t.Fatalf("dns plan missing: %+v", out.DNS)
	}
	if out.Failures == nil {
		t.Fatal("failures must be a list, not null")
	}
}

func TestTraceFailuresAggregate(t *testing.T) {
	home := t.TempDir()
	s, err := New(Config{Home: home, Core: nopCore{}, SystemProxy: nopProxy{}})
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	s.reqs.add([]core.Connection{
		{ID: "1", Host: "api.notion.so", Chain: []string{"DIRECT"}, Error: "timeout", ErrorCode: core.ReasonConnTimeout, Start: now.Add(-time.Minute), End: now.Add(-time.Minute)},
		{ID: "2", Host: "api.notion.so", Chain: []string{"DIRECT"}, Error: "timeout", ErrorCode: core.ReasonConnTimeout, Start: now.Add(-2 * time.Minute), End: now.Add(-2 * time.Minute)},
		{ID: "3", Host: "tracker.example.net", Chain: []string{"REJECT"}, Error: "rejected", Start: now.Add(-3 * time.Minute), End: now.Add(-3 * time.Minute)},
		{ID: "4", Host: "old.example.com", Chain: []string{"DIRECT"}, Error: "timeout", Start: now.Add(-time.Hour), End: now.Add(-time.Hour)},
		{ID: "5", Host: "fine.example.com", Chain: []string{"DIRECT"}, Start: now.Add(-time.Minute), End: now.Add(-time.Minute)},
	}, nil)
	got := s.traceFailures()
	if len(got) != 2 {
		t.Fatalf("failures %+v", got)
	}
	if got[0].Host != "api.notion.so" || got[0].Count != 2 || got[0].Fix != "proxy" || got[0].Via != api.ViaDirect {
		t.Fatalf("first %+v", got[0])
	}
	if got[1].Host != "tracker.example.net" || got[1].Fix != "allow" {
		t.Fatalf("second %+v", got[1])
	}
}

// Privacy mode is a preference of this computer in state.json, shared
// through the status (so MCP redaction and every window agree).
func TestPrivacyModeSetting(t *testing.T) {
	home := t.TempDir()
	open := func() *Service {
		s, err := New(Config{Home: home, Core: nopCore{}, SystemProxy: nopProxy{}})
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	s := open()
	if s.Status().PrivacyMode || s.Settings().PrivacyMode == nil || *s.Settings().PrivacyMode {
		t.Fatal("privacy on by default")
	}
	on := true
	ch, err := s.PatchSettings(api.SettingsPatch{PrivacyMode: &on, DryRun: true})
	if err != nil || !ch.Changed || ch.Applied {
		t.Fatalf("dry run: %+v %v", ch, err)
	}
	if s.Status().PrivacyMode {
		t.Fatal("dry run saved")
	}
	if ch, err = s.PatchSettings(api.SettingsPatch{PrivacyMode: &on}); err != nil || !ch.Changed || !ch.Applied {
		t.Fatalf("set: %+v %v", ch, err)
	}
	if !s.Status().PrivacyMode {
		t.Fatal("status does not report privacy mode")
	}
	if ch, err := s.PatchSettings(api.SettingsPatch{PrivacyMode: &on}); err != nil || ch.Changed {
		t.Fatalf("again: %+v %v", ch, err)
	}
	// An old client's PUT without the field keeps it.
	if _, err := s.SetSettings(api.Settings{Listen: s.Settings().Listen}); err != nil {
		t.Fatal(err)
	}
	if !s.Status().PrivacyMode {
		t.Fatal("PUT without privacy_mode turned it off")
	}
	if s2 := open(); !s2.Status().PrivacyMode {
		t.Fatal("privacy mode did not survive a restart")
	}
	off := false
	if _, err := s.PatchSettings(api.SettingsPatch{PrivacyMode: &off}); err != nil {
		t.Fatal(err)
	}
	if s.Status().PrivacyMode || strings.Contains(s.Settings().Listen, "privacy") {
		t.Fatal("privacy mode did not turn off")
	}
}
