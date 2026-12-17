package node

import (
	"net/url"
	"reflect"
	"strings"
	"testing"
)

func TestXHTTPShareAndClashRoundTrip(t *testing.T) {
	q := url.Values{
		"security": {"tls"}, "type": {"splithttp"}, "encryption": {"none"},
		"mode": {"stream-up"}, "host": {"cdn.example.net"}, "path": {"/edge?foo=bar"},
		"sni": {"tls.example.net"}, "fp": {"chrome"},
		"extra": {`{"headers":{"X-Token":"fixture-header-secret"}}`},
	}
	n, err := ParseURI("vless://" + tUUID + "@edge.example.net:443?" + q.Encode() + "#XHTTP")
	if err != nil {
		t.Fatal(err)
	}
	if n.Transport.Type != "xhttp" || n.Transport.Host != "cdn.example.net" ||
		n.Transport.Path != "/edge?foo=bar" || n.Transport.Headers["X-Token"] != "fixture-header-secret" ||
		n.TLS.SNI != "tls.example.net" || n.TLS.Fingerprint != "chrome" {
		t.Fatal("XHTTP settings or TLS identity were lost")
	}
	exported, warns, err := ShareURI(*n)
	if err != nil || len(warns) != 0 {
		t.Fatalf("ShareURI: %v %v", err, warns)
	}
	n2, err := ParseURI(exported)
	if err != nil || !reflect.DeepEqual(n, n2) {
		t.Fatalf("share-link round trip changed XHTTP: %v", err)
	}
	p, err := ToClash(*n)
	if err != nil {
		t.Fatal(err)
	}
	n3, err := FromClash(p)
	if err != nil || !reflect.DeepEqual(n, n3) {
		t.Fatalf("Clash round trip changed XHTTP: %v", err)
	}
	if n.Redacted().Transport.Headers["X-Token"] != "***" {
		t.Fatal("custom XHTTP header credential was not masked")
	}
}

func TestXHTTPRejectsUnsupportedOptions(t *testing.T) {
	for _, entry := range []struct{ query, message string }{
		{"mode=unknown", "mode"},
		{"extra=" + url.QueryEscape(`{"downloadSettings":{"address":"example.net"}}`), "extra"},
		{"extra=" + url.QueryEscape(`{"headers":{"Host":"example.net"}}`), "headers"},
		{"extra=%ZZ", "query"},
		{"encryption=advanced", "encryption"},
		{"security=other", "security"},
		{"security=none&pbk=unexpected-key", "security"},
	} {
		if _, err := ParseURI("vless://" + tUUID + "@edge.example.net:443?type=xhttp&" + entry.query); err == nil || !strings.Contains(err.Error(), entry.message) {
			t.Fatalf("unexpected error: %v (want %q)", err, entry.message)
		}
	}
	p := ClashProxy{"name": "xhttp", "type": "vless", "uuid": tUUID, "server": "example.net", "port": 443,
		"network": "xhttp", "xhttp-opts": map[string]any{"download-settings": map[string]any{}}}
	if _, err := FromClash(p); err == nil || !strings.Contains(err.Error(), "xhttp-opts") {
		t.Fatalf("unsupported Clash XHTTP options were not rejected: %v", err)
	}
	p["xhttp-opts"] = map[string]any{"host": "example.net"}
	p["reality-opts"] = map[string]any{"public-key": "fixture"}
	if _, err := FromClash(p); err == nil || !strings.Contains(err.Error(), "TLS parameters") {
		t.Fatalf("REALITY must not be dropped without tls: true: %v", err)
	}
}
