package xray

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/chenhg5/linker/internal/core"
)

const fixture = `{
 "inbounds":[{"tag":"mixed-in","listen":"127.0.0.1","port":1080,"protocol":"socks","settings":{"udp":false}}],
 "outbounds":[{"tag":"ol-11","protocol":"freedom"},{"tag":"ol-22","protocol":"blackhole"},{"tag":"ol-33","protocol":"loopback","settings":{"inboundTag":"group-alias"}}],
 "routing":{"balancers":[{"tag":"Pick","selector":["reserved"],"fallbackTag":"ol-11"}],"rules":[{"type":"field","network":"tcp,udp","balancerTag":"Pick"}]},
 "omnilink":{"groups":[{"name":"Pick","type":"select","selected":"DIRECT","members":["DIRECT","REJECT"]}],"tags":{"DIRECT":"ol-11","REJECT":"ol-22","Pick":"ol-33"}}
}`

func TestReadConfig(t *testing.T) {
	doc, err := readConfig([]byte(fixture))
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.meta.Groups) != 1 || doc.meta.Groups[0].Name != "Pick" || doc.meta.Tags["REJECT"] != "ol-22" {
		t.Fatalf("metadata was not read: %+v", doc.meta)
	}
	if _, ok := doc.raw["omnilink"]; ok {
		t.Fatal("private OmniLink metadata should not go to upstream")
	}
}

func TestStopIsSafeBeforeStart(t *testing.T) {
	c := New(t.TempDir(), filepath.Join(t.TempDir(), "missing-xray"))
	if c.Name() != "xray" || c.Running() {
		t.Fatal("unexpected initial core state")
	}
	if err := c.Available(); err == nil {
		t.Fatal("a missing binary was marked available")
	}
	if err := c.Stop(); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Groups(); !errors.Is(err, core.ErrNotRunning) {
		t.Fatalf("stopped groups error: %v", err)
	}
}

func TestTrackedRelay(t *testing.T) {
	target, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer target.Close()
	go func() {
		c, err := target.Accept()
		if err == nil {
			defer c.Close()
			_, _ = io.Copy(c, c)
		}
	}()
	front, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	s := newInstance()
	s.listeners = append(s.listeners, front)
	defer s.closeNetwork()
	go s.accept(front, target.Addr().String(), "fixture")
	c, err := net.Dial("tcp4", front.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(2 * time.Second))
	if _, err := c.Write([]byte("foo")); err != nil {
		t.Fatal(err)
	}
	b := make([]byte, 3)
	if _, err := io.ReadFull(c, b); err != nil || string(b) != "foo" {
		t.Fatalf("read %q: %v", b, err)
	}
	conns := s.connections()
	if len(conns) != 1 || conns[0].SourcePort == "" || conns[0].Inbound != "fixture" {
		t.Fatalf("unexpected connections: %+v", conns)
	}
	waitUntil(t, func() bool { return s.up.Load() == 3 && s.down.Load() == 3 })
	if err := s.closeConnection(conns[0].ID); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Read(b); err == nil {
		t.Fatal("closing the tracked connection left the socket open")
	}
}

func waitUntil(t *testing.T, pred func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for !pred() {
		if time.Now().After(deadline) {
			t.Fatal("condition not met")
		}
		time.Sleep(time.Millisecond)
	}
}

func TestOfficialXrayLifecycle(t *testing.T) {
	bin := os.Getenv("OMNILINK_XRAY_TEST_BIN")
	if bin == "" {
		t.Skip("set OMNILINK_XRAY_TEST_BIN to the official test binary")
	}
	c := New(t.TempDir(), bin)
	if err := c.Available(); err != nil {
		t.Fatal(err)
	}
	p := unusedPort(t)
	var cfg map[string]any
	if err := json.Unmarshal([]byte(fixture), &cfg); err != nil {
		t.Fatal(err)
	}
	cfg["inbounds"].([]any)[0].(map[string]any)["port"] = p
	b, _ := json.Marshal(cfg)
	if err := c.Check(b); err != nil {
		t.Fatal(err)
	}
	if err := c.Start(b); err != nil {
		t.Fatal(err)
	}
	defer c.Stop()
	if !c.Running() || c.Version() == "" {
		t.Fatal("Xray did not report its version and running status")
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) }))
	defer server.Close()
	var inFlight, peak atomic.Int32
	load := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		now := inFlight.Add(1)
		defer inFlight.Add(-1)
		for previous := peak.Load(); previous < now && !peak.CompareAndSwap(previous, now); previous = peak.Load() {
		}
		time.Sleep(20 * time.Millisecond)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer load.Close()
	var batches sync.WaitGroup
	for range 2 {
		batches.Go(func() {
			names := make([]string, 32)
			for i := range names {
				names[i] = "DIRECT"
			}
			got, err := c.Test(context.Background(), names, load.URL, 2*time.Second)
			if err != nil || len(got) != len(names) {
				t.Errorf("Xray probe batch: %d results, %v", len(got), err)
			}
			for _, delay := range got {
				if delay.MS == 0 {
					t.Errorf("Xray probe failed: %+v", delay)
				}
			}
		})
	}
	batches.Wait()
	if n := peak.Load(); n < 2 || n > 32 {
		t.Fatalf("Xray probe peak = %d, want 2-32 across overlapping calls", n)
	}

	got, err := c.Test(context.Background(), []string{"DIRECT", "REJECT", "Pick", "missing"}, server.URL, 2*time.Second)
	if err != nil || len(got) != 4 || got[0].MS == 0 || got[1].Error == "" || got[2].MS == 0 || got[3].Error == "" {
		t.Fatalf("unexpected probes: %+v, %v", got, err)
	}
	addr := loopback(p)
	proxyURL, _ := url.Parse("http://" + addr)
	client := &http.Client{Timeout: 2 * time.Second, Transport: &http.Transport{
		Proxy: http.ProxyURL(proxyURL), DisableKeepAlives: true,
	}}
	resp, err := client.Get(server.URL)
	if err != nil || resp.StatusCode != http.StatusNoContent {
		t.Fatalf("HTTP proxy: response %v, error %v", resp, err)
	}
	_ = resp.Body.Close()
	waitUntil(t, func() bool {
		up, down, err := c.Totals()
		active, countErr := c.ConnectionCount()
		return err == nil && countErr == nil && active == 0 && up > 0 && down > 0
	})

	held, err := net.DialTimeout("tcp4", addr, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer held.Close()
	_, sourcePort, err := net.SplitHostPort(held.LocalAddr().String())
	if err != nil {
		t.Fatal(err)
	}
	waitUntil(t, func() bool { n, _ := c.ConnectionCount(); return n == 1 })
	active, err := c.Connections()
	if err != nil || len(active) != 1 || active[0].Inbound != "mixed-in" || active[0].SourcePort != sourcePort {
		t.Fatalf("active connections: %+v, %v", active, err)
	}
	if err := c.CloseConnection(active[0].ID); err != nil {
		t.Fatal(err)
	}
	_ = held.SetReadDeadline(time.Now().Add(time.Second))
	if _, err := held.Read(make([]byte, 1)); !errors.Is(err, io.EOF) {
		t.Fatalf("tracked client did not close: %v", err)
	}
	if err := c.Select("Pick", "REJECT"); err != nil {
		t.Fatal(err)
	}
	got, err = c.Test(context.Background(), []string{"Pick"}, server.URL, 2*time.Second)
	if err != nil || len(got) != 1 || got[0].Error == "" {
		t.Fatalf("group did not switch to reject: %+v, %v", got, err)
	}
	groups, err := c.Groups()
	if err != nil || len(groups) != 1 || groups[0].Selected != "REJECT" {
		t.Fatalf("groups after selection: %+v, %v", groups, err)
	}
	occupied, blockedPort, err := reservePort()
	if err != nil {
		t.Fatal(err)
	}
	defer occupied.Close()
	cfg["inbounds"].([]any)[0].(map[string]any)["port"] = blockedPort
	badStart, _ := json.Marshal(cfg)
	if err := c.Start(badStart); err == nil || !strings.Contains(err.Error(), "restored") {
		t.Fatalf("expected a rolled-back failed reload, got %v", err)
	}
	if !c.Running() {
		t.Fatal("previous instance was not restored")
	}
	groups, err = c.Groups()
	if err != nil || len(groups) != 1 || groups[0].Selected != "REJECT" {
		t.Fatalf("rollback lost group choice: %+v, %v", groups, err)
	}
	cancelCtx, cancel := context.WithCancel(context.Background())
	cancel()
	got, err = c.Test(cancelCtx, []string{"DIRECT", "REJECT", "Pick"}, server.URL, time.Second)
	if err != nil || len(got) != 3 {
		t.Fatalf("cancelled probes: %+v, %v", got, err)
	}
	for _, delay := range got {
		if delay.Error == "" {
			t.Fatalf("cancelled probe returned success: %+v", delay)
		}
	}
	if err := c.Stop(); err != nil || c.Running() {
		t.Fatalf("stop: %v", err)
	}
}

func TestDiagnosticsNeverForwardSecrets(t *testing.T) {
	var logs []core.LogLine
	d := redactedDiagnostics{emit: func(level, text string) {
		logs = append(logs, core.LogLine{Level: level, Text: text})
	}}
	_, _ = d.Write([]byte("2026/12/17 [Error] upstream secret-"))
	_, _ = d.Write([]byte("password\n2026/12/17 [Warning] ss://secret-user\n"))
	if len(logs) != 2 || logs[0].Level != "error" || logs[1].Level != "warn" {
		t.Fatalf("expected severity only: %+v", logs)
	}
	for _, entry := range logs {
		if strings.Contains(entry.Text, "secret") || strings.Contains(entry.Text, "ss://") {
			t.Fatalf("diagnostic leaked native output: %+v", entry)
		}
	}
}

func TestSystemTUNConfigIsNotATCPListener(t *testing.T) {
	tun := `{"tag":"tun-in","protocol":"tun","settings":{"name":"omnilink-xray","mtu":1500,"gateway":["172.31.255.1/30","fdfe:dcba:9876::1/126"],"autoSystemRoutingTable":["0.0.0.0/1","128.0.0.0/1","::/1","8000::/1"],"autoOutboundsInterface":"auto"},"sniffing":{"enabled":true,"destOverride":["http","tls","quic"],"routeOnly":true}}`
	cfg := strings.Replace(fixture, `"inbounds":[`, `"inbounds":[`+tun+",", 1)
	if _, err := readConfig([]byte(cfg)); err == nil {
		t.Fatal("ordinary worker accepted native TUN")
	}
	d, err := readConfigMode([]byte(cfg), true)
	if err != nil {
		t.Fatal(err)
	}
	if !d.tun || len(d.listeners) != 1 || d.listeners[0].Protocol == "tun" {
		t.Fatalf("TUN must not become a TCP listener: %+v", d.listeners)
	}
	gen, _, err := d.engineConfig([]int{44444}, 55555)
	if err != nil {
		t.Fatal(err)
	}
	var got struct{ Inbounds []object }
	var original object
	if err := json.Unmarshal(gen, &got); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(tun), &original); err != nil {
		t.Fatal(err)
	}
	for key, want := range original {
		if string(got.Inbounds[0][key]) != string(want) {
			t.Fatalf("TUN changed at %q", key)
		}
	}
	if string(got.Inbounds[1]["port"]) != "44444" {
		t.Fatal("SOCKS listener did not get the allocated TCP backend")
	}
	for _, mutation := range [][2]string{
		{`"name":"omnilink-xray"`, `"name":"eth0"`},
		{`"mtu":1500`, `"mtu":90000`},
		{`"mtu":1500`, `"mtu":1500,"autoSystemDnsToGateway":true`},
		{`"autoOutboundsInterface":"auto"`, `"autoOutboundsInterface":"eth0"`},
		{`"127.0.0.1"`, `"0.0.0.0"`},
		{`"port":1080`, `"port":80`},
	} {
		if _, err := readConfigMode([]byte(strings.Replace(cfg, mutation[0], mutation[1], 1)), true); err == nil {
			t.Fatalf("system runtime accepted %q", mutation[1])
		}
	}
}
