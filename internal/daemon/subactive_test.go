package daemon

import (
	"context"
	"encoding/base64"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/chenhg5/linker/internal/api"
	"github.com/chenhg5/linker/internal/core"
	"github.com/chenhg5/linker/internal/profile"
)

// subServer serves ss-link subscriptions by path: /a, /b, /c.
func subServer(t *testing.T) *httptest.Server {
	t.Helper()
	cred := base64.RawURLEncoding.EncodeToString([]byte("aes-128-gcm:fixture"))
	ss := func(names ...string) string {
		var out string
		for _, n := range names {
			out += "ss://" + cred + "@127.0.0.1:9#" + n + "\n"
		}
		return out
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/a":
			w.Write([]byte(ss("a-1", "a-2")))
		case "/b":
			w.Write([]byte(ss("b-1", "b-2")))
		case "/c":
			w.Write([]byte(ss("c-1")))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func addLinkSub(t *testing.T, s *Service, srv *httptest.Server, name string) {
	t.Helper()
	var req api.SubscriptionAdd
	req.Name, req.URL, req.Group, req.Update = name, srv.URL+"/"+name, "Proxy", true
	if _, err := s.AddSubscription(context.Background(), req); err != nil {
		t.Fatal(err)
	}
}

// Switching the active subscription: only its nodes remain, the main
// group returns to the line last used with each, and the choice is
// saved. The first subscription added is active; a duplicate URL and a
// subscription with no nodes are refused.
func TestSetActiveSubscription(t *testing.T) {
	srv := subServer(t)
	s, _ := newHistService(t)
	addLinkSub(t, s, srv, "a")
	if s.prof.ActiveSubscription != "a" || s.prof.LinesFrom != "subscription:a" {
		t.Fatalf("first subscription not active: %q %q", s.prof.ActiveSubscription, s.prof.LinesFrom)
	}
	addLinkSub(t, s, srv, "b")
	if s.prof.ActiveSubscription != "a" {
		t.Fatalf("adding b changed the active subscription: %q", s.prof.ActiveSubscription)
	}
	// The same URL again is a duplicate, whatever the name.
	var dup api.SubscriptionAdd
	dup.Name, dup.URL, dup.Update = "a2", srv.URL+"/a", true
	if _, err := s.AddSubscription(context.Background(), dup); err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Fatalf("duplicate URL: %v", err)
	}
	// Only a's nodes are in the configuration.
	r, err := s.resolve(s.prof)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Nodes) != 2 || r.Nodes[0].Name != "a-1" {
		t.Fatalf("nodes: %v", r.Nodes)
	}
	if _, err := s.Select(api.SelectRequest{Group: "Proxy", Member: "a-2"}); err != nil {
		t.Fatal(err)
	}
	if s.st.SubSelected["a"] != "a-2" {
		t.Fatalf("sub_selected: %v", s.st.SubSelected)
	}
	// A dry run changes nothing.
	if _, err := s.SetActiveSubscription(api.SubscriptionActiveRequest{Name: "b", DryRun: true}); err != nil {
		t.Fatal(err)
	}
	if s.prof.ActiveSubscription != "a" {
		t.Fatalf("dry run switched: %q", s.prof.ActiveSubscription)
	}
	// b-2 answered fastest, so the first switch to b lands on it.
	s.delays.record([]core.Delay{{Name: "b-1", MS: 300}, {Name: "b-2", MS: 80}}, time.Now(), nil)
	ch, err := s.SetActiveSubscription(api.SubscriptionActiveRequest{Name: "b"})
	if err != nil {
		t.Fatal(err)
	}
	if ch.Selected == nil || ch.Selected.Member != "b-2" || s.st.Selected["Proxy"] != "b-2" {
		t.Fatalf("switch to b: %+v selected %q", ch, s.st.Selected["Proxy"])
	}
	if s.st.SubSelected["a"] != "a-2" {
		t.Fatalf("leaving a did not remember a-2: %v", s.st.SubSelected)
	}
	for _, info := range s.Subscriptions(false) {
		if info.Active != (info.Name == "b") {
			t.Fatalf("active flag: %+v", info)
		}
	}
	if st := s.Status(); st.ActiveSubscription != "b" || st.Nodes != 2 {
		t.Fatalf("status: active %q nodes %d", st.ActiveSubscription, st.Nodes)
	}
	if _, err := s.Select(api.SelectRequest{Group: "Proxy", Member: "b-1"}); err != nil {
		t.Fatal(err)
	}
	// Back to a: a-2 again; back to b: b-1 again (last used wins over
	// the fastest).
	if ch, err := s.SetActiveSubscription(api.SubscriptionActiveRequest{Name: "a"}); err != nil || ch.Selected == nil || ch.Selected.Member != "a-2" {
		t.Fatalf("back to a: %+v %v", ch, err)
	}
	if ch, err := s.SetActiveSubscription(api.SubscriptionActiveRequest{Name: "b"}); err != nil || ch.Selected == nil || ch.Selected.Member != "b-1" {
		t.Fatalf("back to b: %+v %v", ch, err)
	}
	// Saved in the profile, with lines_from in step.
	p, err := profile.Load(s.profilePath())
	if err != nil || p.ActiveSubscription != "b" || p.LinesFrom != "subscription:b" {
		t.Fatalf("saved profile: %q %q %v", p.ActiveSubscription, p.LinesFrom, err)
	}
	// Unknown and empty subscriptions are refused without switching.
	if _, err := s.SetActiveSubscription(api.SubscriptionActiveRequest{Name: "nope"}); err == nil {
		t.Fatal("unknown subscription accepted")
	}
	var empty api.SubscriptionAdd
	empty.Name, empty.URL = "empty", srv.URL+"/c" // not fetched: no nodes
	if _, err := s.AddSubscription(context.Background(), empty); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetActiveSubscription(api.SubscriptionActiveRequest{Name: "empty"}); err == nil || !strings.Contains(err.Error(), "no nodes") {
		t.Fatalf("empty subscription: %v", err)
	}
	if s.prof.ActiveSubscription != "b" {
		t.Fatalf("refused switch changed active: %q", s.prof.ActiveSubscription)
	}
	// lines/from keeps the active subscription in step (the tray's way).
	if _, err := s.SetLinesFrom(api.LinesFromRequest{Source: "subscription:a"}); err != nil {
		t.Fatal(err)
	}
	if s.prof.ActiveSubscription != "a" || s.st.Selected["Proxy"] != "a-2" {
		t.Fatalf("lines/from to a: active %q selected %q", s.prof.ActiveSubscription, s.st.Selected["Proxy"])
	}
	if _, err := s.SetLinesFrom(api.LinesFromRequest{Source: "all"}); err != nil {
		t.Fatal(err)
	}
	if s.prof.ActiveSubscription != "" || s.prof.LinesFrom != "" {
		t.Fatalf("lines/from all: active %q lines_from %q", s.prof.ActiveSubscription, s.prof.LinesFrom)
	}
	if _, err := s.SetLinesFrom(api.LinesFromRequest{Source: "profile"}); err != nil {
		t.Fatal(err)
	}
	if s.prof.ActiveSubscription != "" {
		t.Fatalf("lines/from profile: active %q", s.prof.ActiveSubscription)
	}
}

// failCore refuses configs naming failOn, at Check or at Start.
type failCore struct {
	fakeCore
	failOn    string
	failStart bool
}

func (c failCore) Check(cfg []byte) error {
	if !c.failStart && strings.Contains(string(cfg), c.failOn) {
		return errors.New("config refused")
	}
	return nil
}

func (c failCore) Start(cfg []byte) error {
	if c.failStart && strings.Contains(string(cfg), c.failOn) {
		return errors.New("start refused")
	}
	return c.fakeCore.Start(cfg)
}

// A switch that fails to compile or to restart rolls back to the
// previous subscription and selection.
func TestSetActiveSubscriptionRollback(t *testing.T) {
	for _, failStart := range []bool{false, true} {
		srv := subServer(t)
		on := true // the core is running, so a switch reloads it
		s, err := New(Config{Home: t.TempDir(), Core: failCore{fakeCore: fakeCore{on: &on}, failOn: "b-1", failStart: failStart}, SystemProxy: nopProxy{}})
		if err != nil {
			t.Fatal(err)
		}
		addLinkSub(t, s, srv, "a")
		addLinkSub(t, s, srv, "b")
		if _, err := s.Select(api.SelectRequest{Group: "Proxy", Member: "a-2"}); err != nil {
			t.Fatal(err)
		}
		if _, err := s.SetActiveSubscription(api.SubscriptionActiveRequest{Name: "b"}); err == nil {
			t.Fatalf("failStart=%v: switch to b accepted", failStart)
		}
		if s.prof.ActiveSubscription != "a" || s.prof.LinesFrom != "subscription:a" {
			t.Fatalf("failStart=%v: active %q lines_from %q, want a", failStart, s.prof.ActiveSubscription, s.prof.LinesFrom)
		}
		if s.st.Selected["Proxy"] != "a-2" || s.st.SubSelected["a"] != "a-2" {
			t.Fatalf("failStart=%v: selected %q sub_selected %v", failStart, s.st.Selected["Proxy"], s.st.SubSelected)
		}
		p, err := profile.Load(s.profilePath())
		if err != nil || p.ActiveSubscription != "a" {
			t.Fatalf("failStart=%v: saved profile active %q %v", failStart, p.ActiveSubscription, err)
		}
	}
}

// Removing the active subscription switches to the next one; removing
// the last clears it.
func TestRemoveActiveSubscription(t *testing.T) {
	srv := subServer(t)
	s, _ := newHistService(t)
	for _, n := range []string{"a", "b", "c"} {
		addLinkSub(t, s, srv, n)
	}
	if _, err := s.SetActiveSubscription(api.SubscriptionActiveRequest{Name: "b"}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.RemoveSubscription(api.NamesRequest{Names: []string{"b"}}); err != nil {
		t.Fatal(err)
	}
	if s.prof.ActiveSubscription != "c" || s.prof.LinesFrom != "subscription:c" {
		t.Fatalf("after removing b: active %q", s.prof.ActiveSubscription)
	}
	if s.st.Selected["Proxy"] != "c-1" {
		t.Fatalf("main group after removing b: %q", s.st.Selected["Proxy"])
	}
	if _, err := s.RemoveSubscription(api.NamesRequest{Names: []string{"c"}}); err != nil {
		t.Fatal(err)
	}
	if s.prof.ActiveSubscription != "a" {
		t.Fatalf("after removing c: active %q, want a", s.prof.ActiveSubscription)
	}
	if _, err := s.RemoveSubscription(api.NamesRequest{Names: []string{"a"}}); err != nil {
		t.Fatal(err)
	}
	if s.prof.ActiveSubscription != "" || s.prof.LinesFrom != "" {
		t.Fatalf("after removing all: active %q lines_from %q", s.prof.ActiveSubscription, s.prof.LinesFrom)
	}
}

// Profiles from before the active subscription migrate on load: the
// lines_from subscription, else the first.
func TestActiveSubscriptionMigration(t *testing.T) {
	write := func(t *testing.T, extra string) string {
		t.Helper()
		home := t.TempDir()
		yaml := "mode: rule\nlisten: 127.0.0.1:7890\n" + extra + `
subscriptions:
  - {name: a, url: https://a.example/sub}
  - {name: b, url: https://b.example/sub}
groups:
  - {name: Proxy, type: select, proxies: [DIRECT]}
rules:
  - MATCH,Proxy
`
		if err := os.WriteFile(filepath.Join(home, "profile.yaml"), []byte(yaml), 0o600); err != nil {
			t.Fatal(err)
		}
		return home
	}
	for _, c := range []struct{ extra, want string }{
		{"", "a"},
		{"lines_from: subscription:b\n", "b"},
		{"lines_from: profile\n", "a"},
		{"active_subscription: b\n", "b"},
	} {
		home := write(t, c.extra)
		on := false
		s, err := New(Config{Home: home, Core: fakeCore{on: &on}, SystemProxy: nopProxy{}})
		if err != nil {
			t.Fatal(err)
		}
		if s.prof.ActiveSubscription != c.want || s.prof.LinesFrom != "subscription:"+c.want {
			t.Errorf("%q: active %q lines_from %q, want %s", c.extra, s.prof.ActiveSubscription, s.prof.LinesFrom, c.want)
		}
		p, err := profile.Load(filepath.Join(home, "profile.yaml"))
		if err != nil || p.ActiveSubscription != c.want {
			t.Errorf("%q: saved active %q %v", c.extra, p.ActiveSubscription, err)
		}
	}
}

const fileSubYAML = `proxies:
  - {name: f-1, type: ss, server: 127.0.0.1, port: 9, cipher: aes-128-gcm, password: fixture}
  - {name: f-2, type: ss, server: 127.0.0.1, port: 9, cipher: aes-128-gcm, password: fixture}
`

// File subscriptions: preview, add (own copy kept, first is active),
// duplicates refused, updates skip them, replace re-imports, removal
// deletes the copy.
func TestFileSubscription(t *testing.T) {
	s, _ := newHistService(t)
	ctx := context.Background()

	prev, err := s.PreviewSubscriptionFile(api.SubscriptionPreviewFile{FileName: "airport.yaml", Content: fileSubYAML})
	if err != nil || prev.Nodes != 2 || prev.Format != "clash" || prev.Name != "airport" {
		t.Fatalf("preview: %+v %v", prev, err)
	}
	if _, err := s.PreviewSubscriptionFile(api.SubscriptionPreviewFile{FileName: "x.yaml", Content: "not a subscription"}); err == nil {
		t.Fatal("bad content previewed")
	}
	if _, err := s.PreviewSubscriptionFile(api.SubscriptionPreviewFile{FileName: "x.yaml", Content: "proxies: []\n"}); err == nil {
		t.Fatal("empty file previewed")
	}

	ch, err := s.AddSubscriptionFile(api.SubscriptionAddFile{FileName: "airport.yaml", Content: fileSubYAML, Group: "Proxy"})
	if err != nil {
		t.Fatal(err)
	}
	if !ch.Applied || s.prof.ActiveSubscription != "airport" {
		t.Fatalf("add-file: %+v active %q", ch, s.prof.ActiveSubscription)
	}
	sub := s.prof.Subscriptions[0]
	if sub.Kind != profile.SubscriptionFile || sub.FileName != "airport.yaml" || sub.URL != "" || sub.Interval != "" {
		t.Fatalf("subscription: %+v", sub)
	}
	stored := s.subFilePath("airport")
	fi, err := os.Stat(stored)
	if err != nil || fi.Mode().Perm() != 0o600 {
		t.Fatalf("stored copy: %v %v", fi, err)
	}
	if b, _ := os.ReadFile(stored); string(b) != fileSubYAML {
		t.Fatalf("stored content differs")
	}
	infos := s.Subscriptions(false)
	if len(infos) != 1 || !infos[0].Active || infos[0].Kind != "file" || infos[0].URL != "" || infos[0].Nodes != 2 {
		t.Fatalf("info: %+v", infos)
	}
	// The same name, and the same content under another name, are refused.
	if _, err := s.AddSubscriptionFile(api.SubscriptionAddFile{Name: "airport", FileName: "other.yaml", Content: strings.Replace(fileSubYAML, "f-1", "g-1", 1)}); err == nil {
		t.Fatal("duplicate name accepted")
	}
	if _, err := s.AddSubscriptionFile(api.SubscriptionAddFile{Name: "copy", FileName: "copy.yaml", Content: fileSubYAML}); err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Fatalf("duplicate content: %v", err)
	}
	// Updates skip file subscriptions: all of them silently, a named one
	// with a skipped result and no failure recorded.
	if res, err := s.UpdateSubscriptions(ctx, nil); err != nil || len(res) != 0 {
		t.Fatalf("update all: %v %v", res, err)
	}
	res, err := s.UpdateSubscriptions(ctx, []string{"airport"})
	if err != nil || len(res) != 1 || !strings.Contains(res[0].Error, "local file") {
		t.Fatalf("update named file: %v %v", res, err)
	}
	if c := s.loadSub("airport"); c.Failures != 0 || c.LastError != "" || len(c.Nodes) != 2 {
		t.Fatalf("cache after update: %+v", c)
	}
	s.AutoUpdate(ctx) // must not fetch or fail

	// Replace re-imports; bad content and a link subscription are refused.
	newYAML := strings.Replace(fileSubYAML, "f-2", "f-3", 1)
	if _, err := s.ReplaceSubscriptionFile(api.SubscriptionReplaceFile{Name: "airport", FileName: "airport2.yml", Content: newYAML}); err != nil {
		t.Fatal(err)
	}
	if c := s.loadSub("airport"); len(c.Nodes) != 2 || c.Nodes[1].Name != "f-3" {
		t.Fatalf("cache after replace: %+v", c.Nodes)
	}
	if s.prof.Subscriptions[0].FileName != "airport2.yml" {
		t.Fatalf("file name after replace: %q", s.prof.Subscriptions[0].FileName)
	}
	if b, _ := os.ReadFile(stored); string(b) != newYAML {
		t.Fatal("stored copy not replaced")
	}
	if _, err := s.ReplaceSubscriptionFile(api.SubscriptionReplaceFile{Name: "airport", Content: "junk"}); err == nil {
		t.Fatal("bad replacement accepted")
	}
	if c := s.loadSub("airport"); c.Nodes[1].Name != "f-3" {
		t.Fatalf("bad replacement changed the cache: %+v", c.Nodes)
	}
	srv := subServer(t)
	addLinkSub(t, s, srv, "a")
	if _, err := s.ReplaceSubscriptionFile(api.SubscriptionReplaceFile{Name: "a", Content: fileSubYAML}); err == nil {
		t.Fatal("replacing a link subscription accepted")
	}
	// Switching between the file subscription and the link one works.
	if _, err := s.SetActiveSubscription(api.SubscriptionActiveRequest{Name: "a"}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetActiveSubscription(api.SubscriptionActiveRequest{Name: "airport"}); err != nil {
		t.Fatal(err)
	}
	// Removing it deletes the stored copy and switches to the next.
	if _, err := s.RemoveSubscription(api.NamesRequest{Names: []string{"airport"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(stored); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("stored copy after removal: %v", err)
	}
	if s.prof.ActiveSubscription != "a" {
		t.Fatalf("active after removing the file subscription: %q", s.prof.ActiveSubscription)
	}
}

// A replacement that fails to compile rolls back to the old file and
// cached nodes.
func TestReplaceFileRollback(t *testing.T) {
	on := false
	s, err := New(Config{Home: t.TempDir(), Core: failCore{fakeCore: fakeCore{on: &on}, failOn: "f-9"}, SystemProxy: nopProxy{}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddSubscriptionFile(api.SubscriptionAddFile{FileName: "airport.yaml", Content: fileSubYAML, Group: "Proxy"}); err != nil {
		t.Fatal(err)
	}
	bad := strings.Replace(fileSubYAML, "f-2", "f-9", 1)
	if _, err := s.ReplaceSubscriptionFile(api.SubscriptionReplaceFile{Name: "airport", Content: bad}); err == nil {
		t.Fatal("replacement with a refused config accepted")
	}
	if c := s.loadSub("airport"); len(c.Nodes) != 2 || c.Nodes[1].Name != "f-2" {
		t.Fatalf("cache after failed replace: %+v", c.Nodes)
	}
	if b, _ := os.ReadFile(s.subFilePath("airport")); string(b) != fileSubYAML {
		t.Fatal("stored copy after failed replace differs")
	}
}

// Previewing a link fetches and parses without saving; errors never
// contain the URL.
func TestPreviewSubscriptionLink(t *testing.T) {
	srv := subServer(t)
	s, _ := newHistService(t)
	prev, err := s.PreviewSubscriptionLink(context.Background(), api.SubscriptionPreviewLink{URL: srv.URL + "/a"})
	if err != nil || prev.Nodes != 2 || prev.Format != "uri-list" {
		t.Fatalf("preview: %+v %v", prev, err)
	}
	if len(s.prof.Subscriptions) != 0 {
		t.Fatalf("preview saved something: %+v", s.prof.Subscriptions)
	}
	if _, err := s.PreviewSubscriptionLink(context.Background(), api.SubscriptionPreviewLink{URL: "ftp://x.example/sub"}); err == nil {
		t.Fatal("ftp URL previewed")
	}
	_, err = s.PreviewSubscriptionLink(context.Background(), api.SubscriptionPreviewLink{URL: srv.URL + "/secret-token-path"})
	if err == nil || strings.Contains(err.Error(), "secret-token-path") {
		t.Fatalf("error leaks the URL: %v", err)
	}
}
