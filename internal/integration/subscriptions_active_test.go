package integration

import (
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/chenhg5/linker/internal/api"
)

// The active subscription through the CLI: the first added is in use,
// sub use switches (only its nodes are listed), all/manual clear it.
func TestActiveSubscriptionThroughCLI(t *testing.T) {
	h := newHarness(t)
	cred := base64.RawURLEncoding.EncodeToString([]byte("aes-128-gcm:fixture"))
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/a":
			w.Write([]byte("ss://" + cred + "@127.0.0.1:9#a-1\nss://" + cred + "@127.0.0.1:9#a-2\n"))
		case "/b":
			w.Write([]byte("ss://" + cred + "@127.0.0.1:9#b-1\n"))
		}
	}))
	defer srv.Close()
	var ch api.Change
	h.ok(&ch, "sub", "add", "--name", "a", "--url", srv.URL+"/a", "--group", "Proxy")
	h.ok(&ch, "sub", "add", "--name", "b", "--url", srv.URL+"/b", "--group", "Proxy")

	var subs []api.SubscriptionInfo
	h.ok(&subs, "sub", "list")
	if len(subs) != 2 || !subs[0].Active || subs[1].Active {
		t.Fatalf("subs: %+v", subs)
	}
	var nodes api.NodeList
	h.ok(&nodes, "node", "list")
	if nodes.Total != 2 {
		t.Fatalf("nodes with a active: %d", nodes.Total)
	}

	h.ok(&ch, "sub", "use", "--name", "b")
	if ch.Selected == nil || ch.Selected.Member != "b-1" {
		t.Fatalf("sub use b: %+v", ch)
	}
	var st api.Status
	h.ok(&st, "status")
	if st.ActiveSubscription != "b" || st.LinesFrom != "subscription:b" || st.Nodes != 1 {
		t.Fatalf("status: active %q lines_from %q nodes %d", st.ActiveSubscription, st.LinesFrom, st.Nodes)
	}
	h.ok(&nodes, "node", "list")
	if nodes.Total != 1 || nodes.Nodes[0].Name != "b-1" {
		t.Fatalf("nodes with b active: %+v", nodes)
	}

	h.ok(&ch, "sub", "use", "--name", "all")
	st = api.Status{}
	h.ok(&st, "status")
	if st.ActiveSubscription != "" || st.Nodes != 3 {
		t.Fatalf("after all: active %q nodes %d", st.ActiveSubscription, st.Nodes)
	}
	if code, _, errs := h.run("sub", "use", "--name", "nope"); code == 0 || !strings.Contains(errs, "nope") {
		t.Fatalf("sub use nope: exit %d %s", code, errs)
	}
}
