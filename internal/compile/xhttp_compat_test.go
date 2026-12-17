package compile

import (
	"strings"
	"testing"

	"github.com/chenhg5/linker/internal/node"
)

func TestSingBoxXHTTPRejectsTrafficWithoutBreakingMixedProfiles(t *testing.T) {
	n := node.Node{Name: "XHTTP", Type: node.TypeVLESS, Server: "example.net", Port: 443,
		UUID: "00000000-0000-4000-8000-000000000001", Transport: &node.Transport{Type: "xhttp"}}
	p, err := NodeConfig(n)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Outbounds) != 1 || p.Outbounds[0]["type"] != "block" ||
		p.Outbounds[0]["tag"] != n.Name || len(p.Outbounds[0]) != 2 ||
		len(p.Warnings) != 1 || !strings.Contains(p.Warnings[0], "XHTTP") {
		t.Fatal("XHTTP needs an explicit warning and must not dial or silently fall back")
	}
}
