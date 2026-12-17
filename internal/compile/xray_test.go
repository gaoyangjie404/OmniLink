package compile

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/chenhg5/linker/internal/node"
	"github.com/chenhg5/linker/internal/profile"
)

const xrayUUID = "11111111-2222-4333-8444-555555555555"

func xrayResolved(t *testing.T, p *profile.Profile) *profile.Resolved {
	t.Helper()
	r, err := p.Resolve(nil)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func xrayDocument(t *testing.T, r *profile.Resolved, opt Options) (obj, []string) {
	t.Helper()
	out, err := Xray(r, opt)
	if err != nil {
		t.Fatal(err)
	}
	var cfg obj
	if err := json.Unmarshal(out.JSON(), &cfg); err != nil {
		t.Fatal(err)
	}
	return cfg, out.Warnings
}

func TestXrayProtocols(t *testing.T) {
	r := xrayResolved(t, profile.Default())
	r.Nodes = []node.Node{
		{Name: "vision", Type: node.TypeVLESS, Server: "example.net", Port: 443, UUID: xrayUUID, Flow: "xtls-rprx-vision", TLS: &node.TLS{Enabled: true, SNI: "example.net", Fingerprint: "chrome", Reality: &node.Reality{PublicKey: strings.Repeat("A", 43), ShortID: "01"}}},
		{Name: "xh", Type: node.TypeVLESS, Server: "example.net", Port: 443, UUID: xrayUUID, Transport: &node.Transport{Type: "xhttp", Path: "/x", Mode: "stream-up", Host: "example.net"}, TLS: &node.TLS{Enabled: true, SNI: "example.net", Fingerprint: "chrome"}},
		{Name: "vm", Type: node.TypeVMess, Server: "example.net", Port: 443, UUID: xrayUUID, Transport: &node.Transport{Type: "grpc", ServiceName: "fixture"}},
		{Name: "ss", Type: node.TypeShadowsocks, Server: "example.net", Port: 8388, Password: "local-test", Method: "aes-256-gcm"},
		{Name: "tr", Type: node.TypeTrojan, Server: "example.net", Port: 443, Password: "local-test", TLS: &node.TLS{Enabled: true}},
		{Name: "so", Type: node.TypeSOCKS, Server: "example.net", Port: 1080, Username: "test", Password: "local-test"},
		{Name: "ht", Type: node.TypeHTTP, Server: "example.net", Port: 3128, Username: "test", Password: "local-test"},
		{Name: "hy", Type: node.TypeHysteria2, Server: "example.net", Port: 443, Password: "local-test"},
		{Name: "tu", Type: node.TypeTUIC, Server: "example.net", Port: 443, Password: "local-test"},
	}
	cfg, warnings := xrayDocument(t, r, Options{})
	meta := cfg["omnilink"].(map[string]any)
	tags := meta["tags"].(map[string]any)
	out := map[string]map[string]any{}
	for _, raw := range cfg["outbounds"].([]any) {
		value := raw.(map[string]any)
		out[value["tag"].(string)] = value
	}
	for name, protocol := range map[string]string{"vision": "vless", "xh": "vless", "vm": "vmess", "ss": "shadowsocks", "tr": "trojan", "so": "socks", "ht": "http", "hy": "blackhole", "tu": "blackhole"} {
		if x := out[tags[name].(string)]; x["protocol"] != protocol {
			t.Fatalf("node %q protocol = %v, want %q", name, x["protocol"], protocol)
		}
	}
	vision := out[tags["vision"].(string)]["streamSettings"].(map[string]any)
	if vision["security"] != "reality" || vision["realitySettings"].(map[string]any)["fingerprint"] != "chrome" {
		t.Fatalf("unexpected Vision REALITY transport: %v", vision)
	}
	vless := out[tags["vision"].(string)]["settings"].(map[string]any)
	if b, _ := json.Marshal(vless); !strings.Contains(string(b), "xtls-rprx-vision") {
		t.Fatal("Vision flow discarded")
	}
	xh := out[tags["xh"].(string)]["streamSettings"].(map[string]any)
	if xh["network"] != "xhttp" || xh["xhttpSettings"].(map[string]any)["path"] != "/x" || xh["xhttpSettings"].(map[string]any)["mode"] != "stream-up" {
		t.Fatalf("XHTTP lost its path: %v", xh)
	}
	xrayNativeCheck(t, cfg)
	if len(warnings) != 2 || !strings.Contains(strings.Join(warnings, " "), "hysteria2") {
		t.Fatalf("unsupported protocols must be reported: %v", warnings)
	}
}

func TestXrayGroupsAndRules(t *testing.T) {
	p := profile.Default()
	p.Proxies = []profile.ProxyEntry{
		{Node: node.Node{Name: "Line", Type: node.TypeSOCKS, Server: "127.0.0.1", Port: 1080}},
		{Node: node.Node{Name: "Line2", Type: node.TypeHTTP, Server: "127.0.0.1", Port: 3128}},
	}
	p.Groups = []profile.Group{
		{Name: "Main", Type: profile.GroupSelect, Proxies: []string{"Auto", "Line"}},
		{Name: "Auto", Type: profile.GroupSmart, Proxies: []string{"Line", "Line2"}},
		{Name: "Spread", Type: profile.GroupLoadBalance, Proxies: []string{"Line", "Line2"}},
	}
	p.Rules = []string{"DOMAIN-SUFFIX,example.net,Main", "IP-CIDR,192.0.2.0/24,REJECT,no-resolve", "MATCH,Spread"}
	cfg, warnings := xrayDocument(t, xrayResolved(t, p), Options{Selected: map[string]string{"Main": "Auto"}})
	xrayNativeCheck(t, cfg)
	routing := cfg["routing"].(map[string]any)
	balancers := routing["balancers"].([]any)
	if len(balancers) != 3 || routing["domainStrategy"] != "AsIs" {
		t.Fatalf("bad groups/routing strategy: %v", routing)
	}
	tags := cfg["omnilink"].(map[string]any)["tags"].(map[string]any)
	if b := balancers[0].(map[string]any); b["tag"] != "Main" || b["fallbackTag"] != tags["Auto"] {
		t.Fatalf("nested select default was lost: %v", b)
	}
	if b := balancers[1].(map[string]any); b["strategy"].(map[string]any)["type"] != "leastPing" {
		t.Fatalf("smart group was not mapped to leastPing: %v", b)
	}
	rules := routing["rules"].([]any)
	found := slices.ContainsFunc(rules, func(raw any) bool {
		r := raw.(map[string]any)
		d, ok := r["domain"].([]any)
		return ok && len(d) == 1 && d[0] == "domain:example.net" && r["balancerTag"] == "Main"
	})
	if !found || cfg["observatory"] == nil || !strings.Contains(strings.Join(warnings, " "), "smart") {
		t.Fatalf("missing route/observatory/warning: %v %v", routing, warnings)
	}
}

func TestXrayRejectsUnsupportedPolicySemantics(t *testing.T) {
	for _, x := range []struct {
		name string
		edit func(*profile.Profile)
	}{
		{"TUN", func(p *profile.Profile) { p.TUN = true }},
		{"IP-ASN", func(p *profile.Profile) { p.Rules = []string{"IP-ASN,13335,REJECT", "MATCH,DIRECT"} }},
		{"mixed IP resolution", func(p *profile.Profile) {
			p.Rules = []string{"IP-CIDR,192.0.2.0/24,REJECT,no-resolve", "IP-CIDR,10.0.0.0/8,DIRECT", "MATCH,Proxy"}
		}},
		{"custom direct DNS", func(p *profile.Profile) { p.DNS.Direct = []string{"https://1.1.1.1/dns-query"} }},
	} {
		t.Run(x.name, func(t *testing.T) {
			p := profile.Default()
			x.edit(p)
			if _, err := Xray(xrayResolved(t, p), Options{}); err == nil {
				t.Fatal("compile silently discarded unsupported policy")
			}
		})
	}
}

// xrayNativeCheck is optional locally and in CI. The compiler's regular
// JSON and downgrade tests never download data or need a running engine.
func xrayNativeCheck(t *testing.T, cfg obj) {
	t.Helper()
	bin := os.Getenv("OMNILINK_XRAY_TEST_BIN")
	if bin == "" {
		return
	}
	bin, err := filepath.Abs(bin)
	if err != nil {
		t.Fatal(err)
	}
	doc := obj{}
	for key, value := range cfg {
		if key != "omnilink" {
			doc[key] = value
		}
	}
	data, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	config := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(config, data, 0o600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(bin, "run", "-test", "-config", config)
	cmd.Env = append(cmd.Environ(), "XRAY_LOCATION_ASSET="+xrayTestAssets(bin))
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("native Xray validation: %v\n%s", err, output)
	}
}

// The optional native smoke test sends only loopback traffic and verifies
// that a nested selector reaches its selected policy at runtime.
func xrayTestAssets(binary string) string {
	dir := filepath.Dir(binary)
	installed := filepath.Join(dir, "resources", "xray")
	if info, err := os.Stat(installed); err == nil && info.IsDir() {
		return installed
	}
	return dir
}

func TestXrayNativeNestedSelector(t *testing.T) {
	bin := os.Getenv("OMNILINK_XRAY_TEST_BIN")
	if bin == "" {
		t.Skip("set OMNILINK_XRAY_TEST_BIN for native Xray validation")
	}
	bin, err := filepath.Abs(bin)
	if err != nil {
		t.Fatal(err)
	}
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "fixture") }))
	defer upstream.Close()
	freeAddr := func() string {
		t.Helper()
		l, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		addr := l.Addr().String()
		if err := l.Close(); err != nil {
			t.Fatal(err)
		}
		return addr
	}
	addr := freeAddr()
	apiAddr := freeAddr()
	p := profile.Default()
	p.Listen = freeAddr()
	p.BrowserListen = addr
	p.DNS.Remote = nil
	p.Groups = []profile.Group{
		{Name: "Main", Type: profile.GroupSelect, Proxies: []string{"Nested"}},
		{Name: "Nested", Type: profile.GroupSelect, Proxies: []string{profile.PolicyDirect, profile.PolicyReject}},
	}
	p.Rules = []string{"IN-USER,fixture,Main", "MATCH,REJECT"}
	cfg, _ := xrayDocument(t, xrayResolved(t, p), Options{})
	tag := cfg["omnilink"].(map[string]any)["tags"].(map[string]any)[profile.PolicyReject].(string)
	delete(cfg, "omnilink")
	cfg["api"] = obj{"tag": "omnilink-test-api", "listen": apiAddr, "services": []string{"RoutingService"}}
	data, err := json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "native.json")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 7*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, "run", "-config", path)
	cmd.Env = append(cmd.Environ(), "XRAY_LOCATION_ASSET="+xrayTestAssets(bin))
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { cancel(); _ = cmd.Wait() }()
	proxyURL := &url.URL{Scheme: "http", Host: addr, User: url.UserPassword("fixture", "fixture")}
	client := &http.Client{Transport: &http.Transport{Proxy: http.ProxyURL(proxyURL)}, Timeout: time.Second}
	defer client.CloseIdleConnections()
	request := func() (int, string, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, upstream.URL, nil)
		if err != nil {
			return 0, "", err
		}
		resp, err := client.Do(req)
		if err != nil {
			return 0, "", err
		}
		defer resp.Body.Close()
		b, err := io.ReadAll(resp.Body)
		return resp.StatusCode, string(b), err
	}
	for ctx.Err() == nil {
		if code, body, err := request(); err == nil {
			if code != http.StatusOK || body != "fixture" {
				t.Fatalf("nested policy returned HTTP %d: %q", code, body)
			}
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if ctx.Err() != nil {
		t.Fatal("Xray did not route the loopback request before timeout")
	}
	command := func(args ...string) {
		t.Helper()
		cmd := exec.CommandContext(ctx, bin, append([]string{"api", "bo", "--server=" + apiAddr, "-b", "Nested"}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("native selection failed: %v\n%s", err, out)
		}
	}
	unauth := &http.Client{Transport: &http.Transport{Proxy: http.ProxyURL(&url.URL{Scheme: "http", Host: addr})}, Timeout: time.Second}
	defer unauth.CloseIdleConnections()
	response, err := unauth.Get(upstream.URL)
	if err != nil {
		t.Fatal(err)
	}
	_ = response.Body.Close()
	if response.StatusCode != http.StatusProxyAuthRequired {
		t.Fatalf("unauthenticated browser listener returned HTTP %d", response.StatusCode)
	}
	client.CloseIdleConnections()
	command(tag)
	if code, body, err := request(); err == nil && code == http.StatusOK && body == "fixture" {
		t.Fatal("nested live switch bypassed REJECT")
	}
	client.CloseIdleConnections()
	command("-r")
	if code, body, err := request(); err != nil || code != http.StatusOK || body != "fixture" {
		t.Fatalf("nested reset failed: HTTP %d, %q, %v", code, body, err)
	}
}

func TestXrayLinuxTUN(t *testing.T) {
	p := profile.Default()
	p.TUN = true
	off := false
	p.FakeIP, p.TUNStrictRoute = &off, &off
	p.DNS.Remote = []string{"https://1.1.1.1/dns-query"}
	cfg, _ := xrayDocument(t, xrayResolved(t, p), Options{Platform: PlatformLinux, XrayTUN: true})
	var tun obj
	for _, raw := range cfg["inbounds"].([]any) {
		entry := obj(raw.(map[string]any))
		if entry["protocol"] == "tun" {
			tun = entry
			break
		}
	}
	if tun == nil || tun["tag"] != TagTUNIn || tun["port"] != nil || tun["listen"] != nil {
		t.Fatalf("expected native TUN inbound, got %v", tun)
	}
	const golden = `{"protocol":"tun","settings":{"autoOutboundsInterface":"auto","autoSystemRoutingTable":["0.0.0.0/1","128.0.0.0/1","::/1","8000::/1"],"gateway":["172.31.255.1/30","fdfe:dcba:9876::1/126"],"mtu":1500,"name":"omnilink-xray"},"sniffing":{"destOverride":["http","tls","quic"],"enabled":true,"routeOnly":true},"tag":"tun-in"}`
	if got, err := json.Marshal(tun); err != nil || string(got) != golden {
		t.Fatalf("TUN inbound differs from golden config: %s (%v)", got, err)
	}
	rules := cfg["routing"].(map[string]any)["rules"].([]any)
	if first := rules[0].(map[string]any); first["outboundTag"] != "omnilink-tun-dns" || first["port"] != float64(53) {
		t.Fatalf("native DNS route must be evaluated first: %v", first)
	}
	xrayNativeCheck(t, cfg)
	p.TUNMTU = 1420
	cfg, _ = xrayDocument(t, xrayResolved(t, p), Options{Platform: PlatformLinux, XrayTUN: true})
	for _, raw := range cfg["inbounds"].([]any) {
		entry := raw.(map[string]any)
		if entry["protocol"] == "tun" {
			if got := entry["settings"].(map[string]any)["mtu"]; got != float64(1420) {
				t.Fatalf("custom TUN MTU = %v", got)
			}
			xrayNativeCheck(t, cfg)
			return
		}
	}
	t.Fatal("missing custom MTU TUN inbound")
}

func TestXrayLinuxTUNFailsClosed(t *testing.T) {
	on, off := true, false
	for _, tc := range []struct {
		name string
		want string
		edit func(*profile.Profile, *Options)
	}{
		{"no privileged helper", "Linux Xray helper", func(_ *profile.Profile, o *Options) { o.XrayTUN = false }},
		{"macOS", "Linux Xray helper", func(_ *profile.Profile, o *Options) { o.Platform = PlatformDarwin }},
		{"strict routing", "tun_strict_route", func(p *profile.Profile, _ *Options) { p.TUNStrictRoute = nil }},
		{"Fake IP", "fake_ip", func(p *profile.Profile, _ *Options) { p.FakeIP = nil }},
		{"Tailscale", "Tailscale", func(p *profile.Profile, _ *Options) { p.TUNPreserveTailscale = true }},
		{"hostname DNS", "IP-literal DNS", func(p *profile.Profile, _ *Options) { p.DNS.Remote = []string{"https://dns.example.com/dns-query"} }},
		{"gateway DNS loop", "IP-literal DNS", func(p *profile.Profile, _ *Options) { p.DNS.Remote = []string{"172.31.255.2"} }},
		{"IPv4 only", "IPv4-only", func(_ *profile.Profile, o *Options) { o.TUNIPv4Only = true }},
		{"MTU below IPv6 minimum", "tun_mtu", func(p *profile.Profile, _ *Options) { p.TUNMTU = 1279 }},
		{"hostname node", "IP-literal endpoint", func(p *profile.Profile, _ *Options) {
			p.Proxies = []profile.ProxyEntry{{Node: node.Node{Name: "line", Type: node.TypeVLESS, Server: "example.com", Port: 443, UUID: xrayUUID}}}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := profile.Default()
			p.TUN, p.FakeIP, p.TUNStrictRoute = on, &off, &off
			opt := Options{Platform: PlatformLinux, XrayTUN: true}
			tc.edit(p, &opt)
			if _, err := Xray(xrayResolved(t, p), opt); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("want error containing %q, got %v", tc.want, err)
			}
		})
	}
}
