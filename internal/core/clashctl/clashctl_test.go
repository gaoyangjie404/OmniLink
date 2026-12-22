package clashctl

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// fakeController serves the shapes Concord v0.1.0+3 actually returns
// (captured 2026-12-22): Selector/URLTest/Smart group types, a GLOBAL
// group, numeric-string connection ids and node-first chains.
func fakeController(t *testing.T) *Client {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/version", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer s3cret" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		fmt.Fprint(w, `{"meta":true,"version":"v0.1.0"}`)
	})
	mux.HandleFunc("/proxies", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"proxies":{
			"DIRECT":{"name":"DIRECT","type":"Direct"},
			"node-a":{"name":"node-a","type":"Shadowsocks"},
			"PROXY":{"name":"PROXY","type":"Selector","now":"node-a","all":["node-a","SMART","DIRECT"]},
			"SMART":{"name":"SMART","type":"Smart","now":"node-a","all":["node-a"]},
			"GLOBAL":{"name":"GLOBAL","type":"Selector","now":"DIRECT","all":["DIRECT","node-a","PROXY","SMART"]}
		}}`)
	})
	mux.HandleFunc("/connections", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"downloadTotal":10800,"uploadTotal":1570,"memory":27566080,"connections":[{
			"id":"2","upload":773,"download":5399,"start":"2026-12-22T05:47:33.921Z",
			"chains":["DIRECT","PROXY"],"rule":"DomainSuffix",
			"metadata":{"network":"tcp","type":"HTTPS","sourceIP":"127.0.0.1","destinationIP":"198.19.0.1",
			"sourcePort":"50188","destinationPort":"443","inboundName":"DEFAULT-MIXED","host":"example.com"}
		}]}`)
	})
	mux.HandleFunc("/proxies/DIRECT/delay", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"delay":246}`)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return &Client{Name: "Concord", Addr: strings.TrimPrefix(srv.URL, "http://"), Secret: "s3cret",
		GroupOrder: []string{"PROXY", "SMART"}}
}

func TestGroupsSmartAndGlobalFiltered(t *testing.T) {
	c := fakeController(t)
	groups, err := c.Groups()
	if err != nil {
		t.Fatal(err)
	}
	if len(groups) != 2 || groups[0].Name != "PROXY" || groups[0].Type != "select" {
		t.Fatalf("groups = %+v", groups)
	}
	if groups[1].Name != "SMART" || groups[1].Type != "smart" || groups[1].Selected != "node-a" {
		t.Fatalf("smart group = %+v", groups[1])
	}
	if v, err := c.Version(); err != nil || v != "v0.1.0" {
		t.Fatalf("version = %q, %v", v, err)
	}
}

func TestConnectionsAndTotals(t *testing.T) {
	c := fakeController(t)
	up, down, err := c.Totals()
	if err != nil || up != 1570 || down != 10800 {
		t.Fatalf("totals = %d/%d, %v", up, down, err)
	}
	conns, err := c.Connections()
	if err != nil || len(conns) != 1 {
		t.Fatalf("connections = %+v, %v", conns, err)
	}
	cn := conns[0]
	if cn.ID != "2" || cn.Host != "example.com" || cn.Rule != "DomainSuffix" {
		t.Fatalf("connection = %+v", cn)
	}
	if len(cn.Chain) != 2 || cn.Chain[0] != "PROXY" || cn.Chain[1] != "DIRECT" {
		t.Fatalf("chain = %v, want group-first", cn.Chain)
	}
	if n, err := c.ConnectionCount(); err != nil || n != 1 {
		t.Fatalf("count = %d, %v", n, err)
	}
}

func TestDelay(t *testing.T) {
	c := fakeController(t)
	out, err := c.Test(context.Background(), []string{"DIRECT"}, "", 5*time.Second)
	if err != nil || len(out) != 1 || out[0].MS != 246 {
		t.Fatalf("delay = %+v, %v", out, err)
	}
}

func TestGroupType(t *testing.T) {
	for in, want := range map[string]string{
		"Selector": "select", "URLTest": "url-test", "Fallback": "fallback",
		"LoadBalance": "load-balance", "Smart": "smart", "Shadowsocks": "", "Direct": "",
	} {
		if got := GroupType(in); got != want {
			t.Errorf("GroupType(%q) = %q, want %q", in, got, want)
		}
	}
}
