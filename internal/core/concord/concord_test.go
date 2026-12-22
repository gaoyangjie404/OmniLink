package concord

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestGuardSections(t *testing.T) {
	if err := guardSections([]byte("mode: rule\n")); err != nil {
		t.Fatal(err)
	}
	if err := guardSections([]byte("tun:\n  enable: false\n")); err != nil {
		t.Fatal(err)
	}
	err := guardSections([]byte("tun:\n  enable: true\n"))
	if err == nil || !strings.Contains(err.Error(), "enhanced mode (TUN) is not available") {
		t.Fatalf("tun guard = %v", err)
	}
	err = guardSections([]byte("mitm:\n  enable: true\n"))
	if err == nil || !strings.Contains(err.Error(), "MITM") {
		t.Fatalf("mitm guard = %v", err)
	}
}

func TestCleanEngineTextMasksURLs(t *testing.T) {
	got := cleanEngineText("fetch https://example.com/sub?token=secret123 failed")
	if strings.Contains(got, "secret123") || strings.Contains(got, "example.com") {
		t.Fatalf("cleaned = %q", got)
	}
}

// verifyGroups runs against a fake controller: a group Concord emptied
// fails, dropped members become warnings.
func TestVerifyGroups(t *testing.T) {
	serve := func(proxies string) *Core {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			fmt.Fprint(w, proxies)
		}))
		t.Cleanup(srv.Close)
		c := New(t.TempDir(), filepath.Join(t.TempDir(), "concord-engine"))
		c.ctrl = strings.TrimPrefix(srv.URL, "http://")
		return c
	}
	config := []byte(`
proxy-groups:
  - {name: PROXY, type: select, proxies: [node-a, node-b, DIRECT]}
  - {name: AUTO, type: url-test, proxies: [node-a, node-b]}
`)
	// node-b skipped at runtime: warning, no failure.
	c := serve(`{"proxies":{
		"PROXY":{"name":"PROXY","type":"Selector","now":"node-a","all":["node-a","DIRECT"]},
		"AUTO":{"name":"AUTO","type":"URLTest","now":"node-a","all":["node-a"]}
	}}`)
	if err := c.verifyGroups(config); err != nil {
		t.Fatal(err)
	}
	if w := c.Warnings(); len(w) != 1 || !strings.Contains(w[0], "node-b") {
		t.Fatalf("warnings = %v", w)
	}
	// AUTO emptied: start must fail so the daemon rolls back.
	c = serve(`{"proxies":{
		"PROXY":{"name":"PROXY","type":"Selector","now":"DIRECT","all":["DIRECT"]},
		"AUTO":{"name":"AUTO","type":"URLTest","now":"","all":[]}
	}}`)
	err := c.verifyGroups(config)
	if err == nil || !strings.Contains(err.Error(), "AUTO") {
		t.Fatalf("empty group error = %v", err)
	}
}

// Check drives a fake engine script that mimics `concord -t` output.
func TestCheckParsesWarnings(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell-script fake engine")
	}
	dir := t.TempDir()
	engine := filepath.Join(dir, "concord-engine")
	script := "#!/bin/sh\n" +
		"echo '{\"warnings\":[{\"level\":\"warning\",\"code\":\"proxy_quarantined\",\"path\":\"proxies.node-weird\",\"message\":\"node-weird: proxy type '\\''zerotier'\\'' is not supported by this core\",\"subject\":{\"kind\":\"node\",\"name\":\"node-weird\"}},{\"level\":\"info\",\"code\":\"x\",\"path\":\"y\",\"message\":\"just info\"}]}'\n"
	if err := os.WriteFile(engine, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	c := New(t.TempDir(), engine)
	if err := c.Available(); err != nil {
		t.Skipf("engine cannot run here: %v", err)
	}
	if err := c.Check([]byte("mode: rule\n")); err != nil {
		t.Fatal(err)
	}
	w := c.Warnings()
	if len(w) != 1 || !strings.Contains(w[0], "node-weird") {
		t.Fatalf("warnings = %v, want only the warning-level entry", w)
	}
	// The check config never lingers with credentials in it.
	if _, err := os.Stat(filepath.Join(c.workDir(), "check.yaml")); !os.IsNotExist(err) {
		t.Fatalf("check.yaml left behind: %v", err)
	}
}

func TestCheckRejectsErrorReport(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell-script fake engine")
	}
	dir := t.TempDir()
	engine := filepath.Join(dir, "concord-engine")
	script := "#!/bin/sh\necho '{\"error\":\"proxy group[3]: unsupported type: relay\"}'\nexit 1\n"
	if err := os.WriteFile(engine, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	c := New(t.TempDir(), engine)
	if err := c.Available(); err != nil {
		t.Skipf("engine cannot run here: %v", err)
	}
	err := c.Check([]byte("mode: rule\n"))
	if err == nil || !strings.Contains(err.Error(), "relay") {
		t.Fatalf("check error = %v", err)
	}
}

func TestAvailableMissingEngine(t *testing.T) {
	c := New(t.TempDir(), filepath.Join(t.TempDir(), "concord-engine"))
	err := c.Available()
	if err == nil {
		t.Fatal("missing engine reported available")
	}
	if v := c.Version(); v != "" {
		t.Fatalf("version without engine = %q", v)
	}
}
