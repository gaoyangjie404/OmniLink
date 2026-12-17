package helper

import (
	"strings"
	"testing"

	"github.com/chenhg5/linker/internal/compile"
	"github.com/chenhg5/linker/internal/node"
	"github.com/chenhg5/linker/internal/profile"
)

const approvedXrayTUN = `{
  "log":{"loglevel":"warning"},
  "inbounds":[{"tag":"tun-in","protocol":"tun","settings":{"name":"omnilink-xray","mtu":1500,"gateway":["172.31.255.1/30","fdfe:dcba:9876::1/126"],"autoSystemRoutingTable":["0.0.0.0/1","128.0.0.0/1","::/1","8000::/1"],"autoOutboundsInterface":"auto"},"sniffing":{"enabled":true,"destOverride":["http","tls","quic"],"routeOnly":true}}],
  "outbounds":[{"tag":"ol-0000000000000000","protocol":"blackhole"},{"tag":"ol-0000000000000001","protocol":"freedom"},{"tag":"omnilink-tun-dns","protocol":"dns"}],
  "routing":{"domainStrategy":"AsIs","rules":[{"type":"field","inboundTag":["tun-in"],"port":53,"outboundTag":"omnilink-tun-dns"},{"type":"field","inboundTag":["tun-in"],"outboundTag":"ol-0000000000000001"}],"balancers":[]},
  "omnilink":{"groups":[],"tags":{"REJECT":"ol-0000000000000000","DIRECT":"ol-0000000000000001"}},
  "stats":{},"policy":{"system":{"statsInboundUplink":true,"statsInboundDownlink":true}},
  "dns":{"tag":"omnilink-dns","servers":["https://1.1.1.1/dns-query"]}
}`

func TestSanitizeXrayTUN(t *testing.T) {
	config, err := sanitizeXrayConfig([]byte(approvedXrayTUN))
	if err != nil {
		t.Fatal(err)
	}
	roundtrip, err := sanitizeXrayConfig(config)
	if err != nil || string(roundtrip) != string(config) {
		t.Fatal("approved Xray JSON is not canonical")
	}
}

func TestSanitizeXrayTUNRejectsUnsafeConfig(t *testing.T) {
	for _, tc := range []struct{ name, old, new string }{
		{"duplicate", `"log":`, `"log":{},"log":`},
		{"escaped duplicate", `"log":`, `"\u006cog":{},"log":`},
		{"ambiguous", `"log":`, `"Log":`},
		{"log file", `"loglevel"`, `"access":"not-allowed.log","loglevel"`},
		{"api", `"stats":{}`, `"stats":{},"api":{}`},
		{"metrics", `"stats":{}`, `"stats":{},"metrics":{}`},
		{"interface", `"name":"omnilink-xray"`, `"name":"unapproved"`},
		{"route table", `"0.0.0.0/1"`, `"0.0.0.0/0"`},
		{"invalid TUN MTU", `"mtu":1500`, `"mtu":9001`},
		{"dns mutation", `"mtu":1500`, `"mtu":1500,"autoSystemDnsToGateway":true`},
		{"unsafe listener", `"inbounds":[`, `"inbounds":[{"tag":"test","protocol":"http","listen":"0.0.0.0","port":1080,"settings":{}},`},
		{"unsafe listener port", `"inbounds":[`, `"inbounds":[{"tag":"test","protocol":"http","listen":"127.0.0.1","port":80,"settings":{}},`},
		{"unsafe sniffing", `"routeOnly":true`, `"routeOnly":false`},
		{"unsafe route address", `"port":53`, `"ip":["geoip:test:rules"],"port":53`},
		{"external rules", `"type":"field","inboundTag":["tun-in"],"outboundTag"`, `"type":"field","domain":["ext:test:rules"],"inboundTag":["tun-in"],"outboundTag"`},
		{"dns interception", `"port":53`, `"port":54`},
		{"resolver bootstrap", `"https://1.1.1.1/dns-query"`, `"https://resolver.invalid/dns-query"`},
		{"arbitrary tls input", `"protocol":"freedom"`, `"protocol":"freedom","streamSettings":{"tlsSettings":{"certificates":[]}}`},
		{"trailing value", "\n}", "\n}{}"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			config := strings.Replace(approvedXrayTUN, tc.old, tc.new, 1)
			if config == approvedXrayTUN {
				t.Fatal("test mutation not applied")
			}
			if data, err := sanitizeXrayConfig([]byte(config)); err == nil || data != nil {
				t.Fatal("unexpected acceptance")
			}
		})
	}
}

func TestSanitizeCompilerXrayTUN(t *testing.T) {
	p := profile.Default()
	off := false
	p.TUN, p.TUNStrictRoute, p.FakeIP = true, &off, &off
	p.DNS.Remote = []string{"1.1.1.1"}
	p.Proxies = []profile.ProxyEntry{
		{Node: node.Node{
			Name: "Line", Type: node.TypeVLESS, Server: "192.0.2.50", Port: 443,
			UUID:      "11111111-2222-4333-8444-555555555555",
			TLS:       &node.TLS{Enabled: true, SNI: "fixture.invalid", Fingerprint: "chrome"},
			Transport: &node.Transport{Type: "xhttp", Path: "/x", Mode: "stream-up", Headers: map[string]string{"X-Test": "value"}},
		}},
	}
	p.Groups = []profile.Group{
		{Name: "Main", Type: profile.GroupSelect, Proxies: []string{"Auto", "Line"}},
		{Name: "Auto", Type: profile.GroupURLTest, Proxies: []string{"Line"}},
	}
	p.Rules = []string{"GEOSITE,cn,DIRECT", "GEOIP,private,REJECT,no-resolve", "MATCH,Main"}
	r, err := p.Resolve(nil)
	if err != nil {
		t.Fatal(err)
	}
	c, err := compile.Xray(r, compile.Options{Platform: compile.PlatformLinux, XrayTUN: true})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := sanitizeXrayConfig(c.JSON()); err != nil {
		t.Fatal("the helper rejected the compiler's Linux TUN config")
	}
}
