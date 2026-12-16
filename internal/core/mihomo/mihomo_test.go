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
		t.Fatalf("groups = %+v, want Proxy and Auto only", groups)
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

func TestMissingBinaryError(t *testing.T) {
	t.Setenv("LINKER_MIHOMO_BIN", "")
	c := New(t.TempDir())
	c.bin = ""
	// Point PATH at an empty dir so a system mihomo cannot be found.
	t.Setenv("PATH", t.TempDir())
	err := c.Check([]byte("mixed-port: 7890\n"))
	if err == nil || !strings.Contains(err.Error(), "mihomo binary not found") {
		t.Fatalf("Check error = %v, want the where-to-put-it error", err)
	}
	if !strings.Contains(err.Error(), "LINKER_MIHOMO_BIN") {
		t.Fatalf("Check error should name LINKER_MIHOMO_BIN: %v", err)
	}
}

func TestParseLogLine(t *testing.T) {
	line := parseLogLine(`time="2026-12-17T00:00:00+08:00" level=warning msg="[TCP] dial failed"`)
	if line.Level != "warn" || line.Text != "[TCP] dial failed" {
		t.Fatalf("line = %+v", line)
	}
}
