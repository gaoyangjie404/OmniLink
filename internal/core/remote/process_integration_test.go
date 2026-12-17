package remote

import (
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func workerPort(t *testing.T) int {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port
}

func TestRealWorkers(t *testing.T) {
	dir := os.Getenv("OMNILINK_TEST_CORE_DIR")
	if !filepath.IsAbs(dir) {
		t.Skip("set OMNILINK_TEST_CORE_DIR to absolute path containing worker binaries")
	}
	if !ordinaryUser() {
		t.Skip("requires ordinary process")
	}
	suffix := ""
	if runtime.GOOS == "windows" {
		suffix = ".exe"
	}
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "worker proxy OK") }))
	defer target.Close()
	t.Run("mihomo-start-and-proxy", func(t *testing.T) {
		port, control := workerPort(t), workerPort(t)
		p := NewProcess("mihomo", filepath.Join(dir, "omnilink-core-mihomo"+suffix), "--home", t.TempDir())
		defer p.Stop()
		cfg := []byte(fmt.Sprintf("mixed-port: %d\nbind-address: 127.0.0.1\nallow-lan: false\nmode: direct\nexternal-controller: 127.0.0.1:%d\nsecret: test-only\nrules:\n  - MATCH,DIRECT\n", port, control))
		if err := p.Check(cfg); err != nil {
			t.Fatal(err)
		}
		if err := p.Start(cfg); err != nil {
			t.Fatal(err)
		}
		if !p.Running() || p.Version() == "" {
			t.Fatal("worker is not ready")
		}
		endpoint, _ := url.Parse(fmt.Sprintf("http://127.0.0.1:%d", port))
		proxy := &http.Client{Transport: &http.Transport{Proxy: http.ProxyURL(endpoint)}, Timeout: 5 * time.Second}
		resp, err := proxy.Get(target.URL)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		body, err := io.ReadAll(resp.Body)
		if err != nil || resp.StatusCode != 200 || string(body) != "worker proxy OK" {
			t.Fatalf("proxy status=%d, body=%q, err=%v", resp.StatusCode, body, err)
		}
		if _, _, err := p.Totals(); err != nil {
			t.Fatal(err)
		}
		if err := p.Stop(); err != nil || p.Running() {
			t.Fatalf("worker stop: %v", err)
		}
	})
	t.Run("sing-box-check-and-start", func(t *testing.T) {
		port := workerPort(t)
		p := NewProcess("sing-box", filepath.Join(dir, "omnilink-core-singbox"+suffix))
		defer p.Stop()
		var cfg map[string]any
		if err := json.Unmarshal([]byte(fmt.Sprintf(`{"inbounds":[{"type":"mixed","tag":"in","listen":"127.0.0.1","listen_port":%d}],"outbounds":[{"type":"direct","tag":"direct"}],"route":{"final":"direct"}}`, port)), &cfg); err != nil {
			t.Fatal(err)
		}
		raw, _ := json.Marshal(cfg)
		if err := p.Check(raw); err != nil {
			t.Fatal(err)
		}
		if p.Version() == "" {
			t.Fatal("worker did not report its version")
		}
		if err := p.Start(raw); err != nil {
			if os.Getenv("OMNILINK_TEST_ALLOW_NETLINK_EPERM") == "1" && strings.Contains(err.Error(), "create netlink socket: operation not permitted") {
				t.Skipf("validated separate sing-box executable and config; network sandbox prevents startup: %v", err)
			}
			t.Fatal(err)
		}
		endpoint, _ := url.Parse(fmt.Sprintf("http://127.0.0.1:%d", port))
		proxy := &http.Client{Transport: &http.Transport{Proxy: http.ProxyURL(endpoint)}, Timeout: 5 * time.Second}
		resp, err := proxy.Get(target.URL)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		body, err := io.ReadAll(resp.Body)
		if err != nil || resp.StatusCode != 200 || string(body) != "worker proxy OK" {
			t.Fatalf("proxy status=%d, body=%q, err=%v", resp.StatusCode, body, err)
		}
	})
}
