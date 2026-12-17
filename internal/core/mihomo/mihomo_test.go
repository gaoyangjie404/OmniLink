package mihomo

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// fakeController is a stand-in mihomo external-controller.
func fakeController(t *testing.T) (*Core, *string) {
	t.Helper()
	selected := ""
	mux := http.NewServeMux()
	mux.HandleFunc("/version", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer testsecret" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		fmt.Fprint(w, `{"version":"v1.19.0"}`)
	})
	mux.HandleFunc("/proxies", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"proxies":{
			"Proxy":{"name":"Proxy","type":"Selector","now":"HK","all":["HK","JP","DIRECT"]},
			"Auto":{"name":"Auto","type":"URLTest","now":"JP","all":["HK","JP"]},
			"HK":{"name":"HK","type":"Trojan"},
			"JP":{"name":"JP","type":"Shadowsocks"},
			"GLOBAL":{"name":"GLOBAL","type":"Selector","now":"HK","all":["HK","JP","DIRECT"]},
			"DIRECT":{"name":"DIRECT","type":"Direct"}
		}}`)
	})
	mux.HandleFunc("/proxies/", func(w http.ResponseWriter, r *http.Request) {
		rest := strings.TrimPrefix(r.URL.Path, "/proxies/")
		if strings.HasSuffix(rest, "/delay") {
			name := strings.TrimSuffix(rest, "/delay")
			if name == "HK" {
				fmt.Fprint(w, `{"delay":42}`)
			} else {
				w.WriteHeader(http.StatusServiceUnavailable)
				fmt.Fprint(w, `{"message":"timeout"}`)
			}
			return
		}
		if r.Method == http.MethodPut {
			var body struct {
				Name string `json:"name"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			selected = rest + "=" + body.Name
			w.WriteHeader(http.StatusNoContent)
			return
		}
		w.WriteHeader(http.StatusNotFound)
	})
	mux.HandleFunc("/connections", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"downloadTotal":2000,"uploadTotal":1000,"connections":[{
			"id":"c1","upload":10,"download":20,"start":"2026-12-17T00:00:00Z",
			"chains":["HK","Proxy"],"rule":"MATCH",
			"metadata":{"network":"tcp","host":"example.com","destinationIP":"1.2.3.4",
			"destinationPort":"443","sourceIP":"127.0.0.1","sourcePort":"50000",
			"process":"curl","type":"HTTP","inboundName":"mixed-in"}}]}`)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	c := New(t.TempDir())
	c.ctrl = strings.TrimPrefix(srv.URL, "http://")
	c.secret = "testsecret"
	return c, &selected
}

func TestClientGroupsSelectTest(t *testing.T) {
	c, selected := fakeController(t)
	groups, err := c.Groups()
	if err != nil {
		t.Fatal(err)
	}
	if len(groups) != 2 {
		t.Fatalf("groups = %+v, want Proxy and Auto only (no built-in GLOBAL)", groups)
	}
	// Sorted by name: Auto, Proxy.
	if groups[0].Name != "Auto" || groups[0].Type != "url-test" || groups[0].Now != "JP" {
		t.Fatalf("Auto = %+v", groups[0])
	}
	if groups[1].Name != "Proxy" || groups[1].Type != "select" || groups[1].Selected != "HK" {
		t.Fatalf("Proxy = %+v", groups[1])
	}
	if err := c.Select("Proxy", "JP"); err != nil {
		t.Fatal(err)
	}
	if *selected != "Proxy=JP" {
		t.Fatalf("selected = %q", *selected)
	}
	delays, err := c.Test(context.Background(), []string{"HK", "JP"}, "", 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if delays[0].MS != 42 || delays[0].Error != "" {
		t.Fatalf("HK delay = %+v", delays[0])
	}
	if delays[1].Error == "" {
		t.Fatalf("JP delay = %+v, want an error", delays[1])
	}
	// Profile order wins over alphabetical: the app treats the first
	// select group as the main one.
	c.groupOrder = []string{"Proxy", "Auto"}
	groups, err = c.Groups()
	if err != nil {
		t.Fatal(err)
	}
	if groups[0].Name != "Proxy" || groups[1].Name != "Auto" {
		t.Fatalf("ordered groups = %+v, want Proxy first", groups)
	}
	if got := groupOrderOf([]byte("proxy-groups:\n  - name: Proxy\n  - name: Auto\n")); len(got) != 2 || got[0] != "Proxy" {
		t.Fatalf("groupOrderOf = %v", got)
	}
}

func TestClientStats(t *testing.T) {
	c, _ := fakeController(t)
	up, down, err := c.Totals()
	if err != nil || up != 1000 || down != 2000 {
		t.Fatalf("totals = %d/%d, %v", up, down, err)
	}
	conns, err := c.Connections()
	if err != nil || len(conns) != 1 {
		t.Fatalf("connections = %+v, %v", conns, err)
	}
	cn := conns[0]
	if cn.Host != "example.com" || cn.Process != "curl" || cn.Rule != "MATCH" {
		t.Fatalf("connection = %+v", cn)
	}
	// Chain is reversed to Linker's group -> node order.
	if len(cn.Chain) != 2 || cn.Chain[0] != "Proxy" || cn.Chain[1] != "HK" {
		t.Fatalf("chain = %v", cn.Chain)
	}
	if n, err := c.ConnectionCount(); err != nil || n != 1 {
		t.Fatalf("count = %d, %v", n, err)
	}
}

func TestEmbeddedCheckStartStop(t *testing.T) {
	c := New(t.TempDir())
	// A bad config is rejected by mihomo's own parser.
	if err := c.Check([]byte("proxies:\n  - name: x\n    type: nosuchtype\n")); err == nil {
		t.Fatal("Check accepted a bad proxy type")
	}
	cfg := []byte("mixed-port: 17890\n" +
		"external-controller: 127.0.0.1:19090\n" +
		"secret: testsecret\n" +
		"mode: rule\n" +
		"proxies: []\n" +
		"proxy-groups:\n" +
		"  - name: Proxy\n" +
		"    type: select\n" +
		"    proxies: [DIRECT]\n" +
		"rules:\n" +
		"  - MATCH,Proxy\n")
	if err := c.Check(cfg); err != nil {
		t.Fatalf("Check: %v", err)
	}
	if err := c.Start(cfg); err != nil {
		t.Fatalf("Start: %v", err)
	}
	if !c.Running() {
		t.Fatal("Running() = false after Start")
	}
	if !MixedPortListening("127.0.0.1:17890") {
		t.Fatal("mixed port not listening after Start")
	}
	groups, err := c.Groups()
	if err != nil {
		t.Fatalf("Groups: %v", err)
	}
	found := false
	for _, g := range groups {
		if g.Name == "Proxy" && g.Type == "select" {
			found = true
		}
	}
	if !found {
		t.Fatalf("groups = %+v, want the Proxy select group", groups)
	}
	// Restart with the same config replaces it in place.
	if err := c.Start(cfg); err != nil {
		t.Fatalf("second Start: %v", err)
	}
	if err := c.Stop(); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	if c.Running() {
		t.Fatal("Running() = true after Stop")
	}
	// Listeners must be gone after Stop.
	deadline := time.Now().Add(5 * time.Second)
	for MixedPortListening("127.0.0.1:17890") && time.Now().Before(deadline) {
		time.Sleep(100 * time.Millisecond)
	}
	if MixedPortListening("127.0.0.1:17890") {
		t.Fatal("mixed port still listening after Stop")
	}
	// Stopping again is a no-op, and the core can start again.
	if err := c.Stop(); err != nil {
		t.Fatal(err)
	}
	if err := c.Start(cfg); err != nil {
		t.Fatalf("Start after Stop: %v", err)
	}
	if err := c.Stop(); err != nil {
		t.Fatal(err)
	}
}

func TestLogLevel(t *testing.T) {
	if logLevel(2) == "" {
		t.Fatal("empty level")
	}
}
