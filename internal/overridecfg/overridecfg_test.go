package overridecfg

import (
	"strings"
	"testing"
)

func TestMergeYAML(t *testing.T) {
	cfg := []byte("mixed-port: 7890\ndns:\n  enable: true\nrules:\n  - MATCH,Proxy\n")
	out, warns := Apply(cfg, false, []Entry{{Name: "g", Merge: "dns:\n  ipv6: false\nprepend-rules:\n  - DOMAIN-SUFFIX,example.com,DIRECT\n"}})
	if len(warns) > 0 {
		t.Fatal(warns)
	}
	s := string(out)
	if !strings.Contains(s, "ipv6: false") || strings.Index(s, "example.com") > strings.Index(s, "MATCH") {
		t.Fatal(s)
	}
}

func TestMergeJSONAndScript(t *testing.T) {
	cfg := []byte(`{"route":{"rules":[{"outbound":"proxy"}]},"dns":{}}`)
	out, warns := Apply(cfg, true, []Entry{
		{Name: "g", Merge: "dns:\n  final: direct\n"},
		{Name: "s", Script: "function main(c){ c.route.rules.unshift({domain_suffix:['x.com'],outbound:'direct'}); return c; }"},
	})
	if len(warns) > 0 {
		t.Fatal(warns)
	}
	if !strings.Contains(string(out), "x.com") || !strings.Contains(string(out), `"final":"direct"`) {
		t.Fatal(string(out))
	}
}

func TestBadScriptFallsBack(t *testing.T) {
	cfg := []byte("rules:\n  - MATCH,Proxy\n")
	out, warns := Apply(cfg, false, []Entry{{Name: "s", Script: "function main(c){ throw new Error('boom'); }"}})
	if len(warns) != 1 || string(out) != string(cfg) {
		t.Fatalf("%v %s", warns, out)
	}
}

func TestValidate(t *testing.T) {
	if ValidateMerge("a: [") == nil || ValidateScript("function main(") == nil {
		t.Fatal("expected errors")
	}
}
