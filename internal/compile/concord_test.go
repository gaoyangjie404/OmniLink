package compile

import (
	"strings"
	"testing"

	"github.com/chenhg5/linker/internal/profile"
	"gopkg.in/yaml.v3"
)

func buildConcord(t *testing.T, y string, opt Options) (map[string]any, *Result) {
	t.Helper()
	p, err := profile.Parse([]byte(y))
	if err != nil {
		t.Fatal(err)
	}
	r, err := p.Resolve(nil)
	if err != nil {
		t.Fatal(err)
	}
	res, err := Concord(r, opt)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := yaml.Unmarshal(res.YAML(), &m); err != nil {
		t.Fatalf("compiled YAML does not parse: %v\n%s", err, res.YAML())
	}
	return m, res
}

func TestConcordVariant(t *testing.T) {
	m, res := buildConcord(t, `
core: concord
listen: 127.0.0.1:7890
tun: true
proxies:
  - uri: "trojan://pw@hk.example.com:443#HK"
  - uri: "ss://YWVzLTI1Ni1nY206cHc@jp.example.com:8388#JP"
groups:
  - {name: Proxy, type: select, proxies: [HK, JP, DIRECT]}
  - {name: Smart, type: smart, proxies: [HK, JP]}
rules:
  - GEOIP,cn,DIRECT
  - GEOSITE,cn,DIRECT
  - MATCH,Proxy
`, Options{Controller: "127.0.0.1:19090", Secret: "s3cret"})
	// Smart groups are native in Concord: no url-test downgrade, no warning.
	groups := m["proxy-groups"].([]any)
	smart := groups[1].(map[string]any)
	if smart["type"] != "smart" {
		t.Fatalf("smart group type = %v, want smart", smart["type"])
	}
	for _, w := range res.Warnings {
		if strings.Contains(w, "smart") && strings.Contains(w, "url-test") {
			t.Fatalf("unexpected smart downgrade warning: %v", res.Warnings)
		}
	}
	// GEOIP goes through mmdb/geox-url, never geodata-mode.
	if _, ok := m["geodata-mode"]; ok {
		t.Fatal("geodata-mode present; Concord ignores it")
	}
	geox := m["geox-url"].(map[string]any)
	if !strings.HasSuffix(geox["mmdb"].(string), "geoip.metadb") {
		t.Fatalf("geox-url.mmdb = %v", geox["mmdb"])
	}
	// TUN is left out with a warning; the trial core is proxy-only.
	if _, ok := m["tun"]; ok {
		t.Fatal("tun section present in Concord config")
	}
	found := false
	for _, w := range res.Warnings {
		if strings.Contains(w, "enhanced mode (TUN) is not available with the Concord core") {
			found = true
		}
	}
	if !found {
		t.Fatalf("warnings = %v, want the TUN warning", res.Warnings)
	}
	// dns.fallback-filter is explicit (Concord's default differs).
	dns := m["dns"].(map[string]any)
	ff := dns["fallback-filter"].(map[string]any)
	if ff["geoip"] != true || ff["geoip-code"] != "CN" {
		t.Fatalf("fallback-filter = %v", ff)
	}
	if m["external-controller"] != "127.0.0.1:19090" || m["secret"] != "s3cret" {
		t.Fatalf("controller = %v", m["external-controller"])
	}
	// No MITM section is ever generated.
	if _, ok := m["mitm"]; ok {
		t.Fatal("mitm section present")
	}
}
