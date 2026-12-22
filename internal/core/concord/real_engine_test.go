package concord

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

// TestRealEngine runs the pinned Concord binary end to end. It only
// runs when CONCORD_ENGINE points at the engine (CI has no engine and
// the ordinary-user check refuses root), e.g.:
//
//	CONCORD_ENGINE=/path/to/concord-engine go test ./internal/core/concord/ -run TestRealEngine
func TestRealEngine(t *testing.T) {
	engine := os.Getenv("CONCORD_ENGINE")
	if engine == "" {
		t.Skip("CONCORD_ENGINE not set")
	}
	c := New(t.TempDir(), engine)
	if err := c.Available(); err != nil {
		t.Fatalf("Available: %v", err)
	}
	config := []byte(`
mode: rule
log-level: warning
mixed-port: 17891
allow-lan: false
external-controller: 127.0.0.1:19091
secret: testsecret
proxies:
  - {name: node-a, type: ss, server: 192.0.2.10, port: 8388, cipher: aes-128-gcm, password: fake, udp: true}
  - {name: node-weird, type: zerotier, server: 192.0.2.12, port: 9993}
proxy-groups:
  - {name: PROXY, type: select, proxies: [node-a, node-weird, DIRECT]}
  - {name: SMART, type: smart, proxies: [node-a, DIRECT], url: "https://www.gstatic.com/generate_204", interval: 300}
rules:
  - MATCH,PROXY
dns:
  enable: true
  enhanced-mode: fake-ip
  fake-ip-range: 198.18.0.1/16
  nameserver: [https://1.1.1.1/dns-query]
`)
	if err := c.Check(config); err != nil {
		t.Fatalf("Check: %v", err)
	}
	if w := c.Warnings(); len(w) == 0 || !strings.Contains(strings.Join(w, " "), "node-weird") {
		t.Fatalf("warnings = %v, want node-weird named", w)
	}
	if err := c.Start(config); err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer c.Stop()
	if !c.Running() {
		t.Fatal("not running after Start")
	}
	if v := c.Version(); v == "" {
		t.Fatal("empty version while running")
	}
	groups, err := c.Groups()
	if err != nil {
		t.Fatal(err)
	}
	var proxy, smart bool
	for _, g := range groups {
		switch g.Name {
		case "PROXY":
			proxy = true
			for _, m := range g.Members {
				if m == "node-weird" {
					t.Fatalf("skipped node still in PROXY: %v", g.Members)
				}
			}
		case "SMART":
			smart = g.Type == "smart"
		}
	}
	if !proxy || !smart {
		t.Fatalf("groups = %+v", groups)
	}
	if err := c.Select("PROXY", "DIRECT"); err != nil {
		t.Fatalf("Select: %v", err)
	}
	// Delay against a local server: no external network needed.
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	defer target.Close()
	out, err := c.Test(context.Background(), []string{"DIRECT"}, target.URL, 10*time.Second)
	if err != nil || len(out) != 1 || out[0].MS <= 0 {
		t.Fatalf("delay = %+v, %v", out, err)
	}
	if _, _, err := c.Totals(); err != nil {
		t.Fatalf("Totals: %v", err)
	}
	if _, err := c.Connections(); err != nil {
		t.Fatalf("Connections: %v", err)
	}
	if err := c.Stop(); err != nil {
		t.Fatal(err)
	}
	if c.Running() {
		t.Fatal("still running after Stop")
	}
	// Config on disk holds credentials: mode 0600.
	info, err := os.Stat(c.workDir() + "/config.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("config.yaml mode = %v, want 0600", info.Mode().Perm())
	}
}
