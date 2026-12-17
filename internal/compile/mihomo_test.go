package compile

import (
	"strings"
	"testing"

	"github.com/chenhg5/linker/internal/profile"
	"gopkg.in/yaml.v3"
)

func buildMihomo(t *testing.T, y string, opt Options) (map[string]any, *Result) {
	t.Helper()
	p, err := profile.Parse([]byte(y))
	if err != nil {
		t.Fatal(err)
	}
	r, err := p.Resolve(nil)
	if err != nil {
		t.Fatal(err)
	}
	res, err := Mihomo(r, opt)
	if err != nil {
		t.Fatal(err)
	}
	// Round-trip through YAML so assertions see what mihomo will see.
	var m map[string]any
	if err := yaml.Unmarshal(res.YAML(), &m); err != nil {
		t.Fatalf("compiled YAML does not parse: %v\n%s", err, res.YAML())
	}
	return m, res
}

func TestMihomoBasic(t *testing.T) {
	m, res := buildMihomo(t, `
core: mihomo
listen: 127.0.0.1:7890
proxies:
  - uri: "trojan://pw@hk.example.com:443#HK"
  - uri: "ss://YWVzLTI1Ni1nY206cHc@jp.example.com:8388#JP"
groups:
  - {name: Proxy, type: select, proxies: [HK, JP, DIRECT]}
  - {name: Auto, type: url-test, proxies: [HK, JP], url: "https://example.com/204", interval: 60s}
rules:
  - DOMAIN-SUFFIX,example.org,DIRECT
  - IP-CIDR,10.0.0.0/8,DIRECT,no-resolve
  - GEOIP,cn,DIRECT
  - MATCH,Proxy
`, Options{Controller: "127.0.0.1:19090", Secret: "s3cret"})
	if len(res.Warnings) != 1 || !strings.Contains(res.Warnings[0], "geo databases") {
		t.Fatalf("warnings = %v, want only the geo download note", res.Warnings)
	}
	if m["mixed-port"] != 7890 || m["mode"] != "rule" {
		t.Fatalf("mixed-port/mode = %v/%v", m["mixed-port"], m["mode"])
	}
	if m["external-controller"] != "127.0.0.1:19090" || m["secret"] != "s3cret" {
		t.Fatalf("controller = %v secret set = %v", m["external-controller"], m["secret"] != nil)
	}
	proxies := m["proxies"].([]any)
	if len(proxies) != 2 {
		t.Fatalf("proxies = %v", proxies)
	}
	hk := proxies[0].(map[string]any)
	if hk["name"] != "HK" || hk["type"] != "trojan" || hk["server"] != "hk.example.com" {
		t.Fatalf("HK proxy = %v", hk)
	}
	groups := m["proxy-groups"].([]any)
	if len(groups) != 2 {
		t.Fatalf("groups = %v", groups)
	}
	auto := groups[1].(map[string]any)
	if auto["type"] != "url-test" || auto["url"] != "https://example.com/204" || auto["interval"] != 60 {
		t.Fatalf("Auto group = %v", auto)
	}
	rules := m["rules"].([]any)
	want := []string{"DOMAIN-SUFFIX,example.org,DIRECT", "IP-CIDR,10.0.0.0/8,DIRECT,no-resolve", "GEOIP,CN,DIRECT", "MATCH,Proxy"}
	if len(rules) != len(want) {
		t.Fatalf("rules = %v", rules)
	}
	for i, w := range want {
		if rules[i] != w {
			t.Fatalf("rule %d = %v, want %v", i, rules[i], w)
		}
	}
	if m["geodata-mode"] != true {
		t.Fatalf("geodata-mode = %v", m["geodata-mode"])
	}
	dns := m["dns"].(map[string]any)
	if dns["enable"] != true || dns["enhanced-mode"] == nil {
		t.Fatalf("dns = %v", dns)
	}
}

func TestMihomoModesAndTUN(t *testing.T) {
	m, _ := buildMihomo(t, base+"mode: global\nglobal: HK\n", Options{})
	if m["mode"] != "global" {
		t.Fatalf("mode = %v", m["mode"])
	}
	if rules := m["rules"].([]any); len(rules) != 1 || rules[0] != "MATCH,HK" {
		t.Fatalf("global rules = %v", rules)
	}
	m, _ = buildMihomo(t, base+"mode: direct\n", Options{})
	if rules := m["rules"].([]any); len(rules) != 1 || rules[0] != "MATCH,DIRECT" {
		t.Fatalf("direct rules = %v", rules)
	}
	m, res := buildMihomo(t, base+"tun: true\nrules:\n  - MATCH,Proxy\n", Options{})
	tun := m["tun"].(map[string]any)
	if tun["enable"] != true || tun["auto-route"] != true {
		t.Fatalf("tun = %v (warnings %v)", tun, res.Warnings)
	}
}

func TestMihomoUnsupportedWarns(t *testing.T) {
	_, res := buildMihomo(t, base+`groups2: []
rules:
  - PROTOCOL,http,Proxy
  - MATCH,Proxy
`, Options{})
	found := false
	for _, w := range res.Warnings {
		if strings.Contains(w, "PROTOCOL") {
			found = true
		}
	}
	if !found {
		t.Fatalf("warnings = %v, want a PROTOCOL warning", res.Warnings)
	}
	// Smart groups approximate to url-test with a warning.
	m, res := buildMihomo(t, `
proxies:
  - uri: "trojan://pw@hk.example.com:443#HK"
groups:
  - {name: Smart, type: smart, proxies: [HK]}
rules:
  - MATCH,Smart
`, Options{})
	g := m["proxy-groups"].([]any)[0].(map[string]any)
	if g["type"] != "url-test" {
		t.Fatalf("smart group type = %v", g["type"])
	}
	found = false
	for _, w := range res.Warnings {
		if strings.Contains(w, "smart") {
			found = true
		}
	}
	if !found {
		t.Fatalf("warnings = %v, want a smart warning", res.Warnings)
	}
}

func TestMihomoMobileRefused(t *testing.T) {
	p, err := profile.Parse([]byte(base))
	if err != nil {
		t.Fatal(err)
	}
	r, err := p.Resolve(nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Mihomo(r, Options{Platform: "ios"}); err == nil {
		t.Fatal("mihomo on iOS: want an error")
	}
}

func TestCustomRulesFirstBothCores(t *testing.T) {
	y := `
listen: 127.0.0.1:7890
proxies:
  - uri: "ss://YWVzLTI1Ni1nY206cHc@jp.example.com:8388#JP"
groups:
  - {name: Proxy, type: select, proxies: [JP, DIRECT]}
custom_rules:
  - DOMAIN-SUFFIX,custom.example,DIRECT
rules:
  - MATCH,Proxy
`
	m, _ := buildMihomo(t, y, Options{})
	rules := m["rules"].([]any)
	if rules[0] != "DOMAIN-SUFFIX,custom.example,DIRECT" {
		t.Fatalf("mihomo rules = %v", rules)
	}
	p, err := profile.Parse([]byte(y))
	if err != nil {
		t.Fatal(err)
	}
	r, err := p.Resolve(nil)
	if err != nil {
		t.Fatal(err)
	}
	res, err := SingBox(r, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(res.JSON()), "custom.example") {
		t.Fatal("sing-box config missing custom rule")
	}
}
