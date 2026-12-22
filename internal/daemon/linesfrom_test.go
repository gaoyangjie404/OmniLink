package daemon

import (
	"context"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"github.com/chenhg5/linker/internal/api"
	"github.com/chenhg5/linker/internal/core"
	"github.com/chenhg5/linker/internal/profile"
)

// The current subscription: the main group takes lines from one source
// (a subscription source is also the active subscription, so only its
// nodes are in the configuration), its line moves to the line last used
// with the source when it is not one of them, and removing the
// subscription switches to the next.
func TestSetLinesFrom(t *testing.T) {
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
			w.Write([]byte(ss("a-1", "a-2", "a-3")))
		case "/b":
			w.Write([]byte(ss("b-1")))
		}
	}))
	defer srv.Close()
	s, _ := newHistService(t)
	ctx := context.Background()
	for _, n := range []string{"a", "b"} {
		var req api.SubscriptionAdd
		req.Name, req.URL, req.Group, req.Update = n, srv.URL+"/"+n, "Proxy", true
		if _, err := s.AddSubscription(ctx, req); err != nil {
			t.Fatal(err)
		}
	}
	// The first subscription is the active one; b's line is not in use.
	if st := s.Status(); st.LinesFrom != "subscription:a" || st.ActiveSubscription != "a" || len(st.Sources) != 2 || st.Sources[0].ID != "subscription:a" || st.Sources[0].Lines != 3 || st.Sources[1].Lines != 0 {
		t.Fatalf("status: %q %q %+v", st.LinesFrom, st.ActiveSubscription, st.Sources)
	}
	// a-2 answered fastest.
	s.delays.record([]core.Delay{{Name: "a-1", MS: 300}, {Name: "a-2", MS: 80}, {Name: "a-3", Error: "timeout"}}, time.Now(), nil)

	// Every line, pick b's, then back to a: the line last used with a
	// (a-1, picked when it was added) wins over the fastest.
	if _, err := s.SetLinesFrom(api.LinesFromRequest{Source: "all"}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Select(api.SelectRequest{Group: "Proxy", Member: "b-1"}); err != nil {
		t.Fatal(err)
	}
	ch, err := s.SetLinesFrom(api.LinesFromRequest{Source: "subscription:a"})
	if err != nil {
		t.Fatal(err)
	}
	if ch.SummaryCode != api.SumLinesSubMoved || ch.SummaryArgs["node"] != "a-1" || ch.SummaryArgs["name"] != "a" {
		t.Fatalf("change: %+v", ch)
	}
	if s.st.Selected["Proxy"] != "a-1" || s.prof.LinesFrom != "subscription:a" || s.prof.ActiveSubscription != "a" {
		t.Fatalf("selected %q, lines_from %q, active %q", s.st.Selected["Proxy"], s.prof.LinesFrom, s.prof.ActiveSubscription)
	}
	r, _ := s.resolve(s.prof)
	if g, _ := r.Group("Proxy"); !slices.Equal(g.Members, []string{"DIRECT", "a-1", "a-2", "a-3"}) {
		t.Fatalf("members: %v", g.Members)
	}
	if st := s.Status(); st.LinesFrom != "subscription:a" {
		t.Fatalf("status lines_from %q", st.LinesFrom)
	}
	// The line is in the source: it stays.
	if ch, _ := s.SetLinesFrom(api.LinesFromRequest{Source: "subscription:a"}); ch.SummaryCode != api.SumLinesSub {
		t.Fatalf("again: %+v", ch)
	}
	// Unknown sources are refused; "all" is every line.
	if _, err := s.SetLinesFrom(api.LinesFromRequest{Source: "subscription:nope"}); err == nil {
		t.Fatal("unknown subscription accepted")
	}
	if ch, err := s.SetLinesFrom(api.LinesFromRequest{Source: "all", DryRun: true}); err != nil || ch.SummaryCode != api.SumLinesAll || s.prof.LinesFrom != "subscription:a" {
		t.Fatalf("dry run: %+v %v (%q)", ch, err, s.prof.LinesFrom)
	}
	// Without measurements the first line of the source is taken.
	if _, err := s.Select(api.SelectRequest{Group: "Proxy", Member: "DIRECT"}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetLinesFrom(api.LinesFromRequest{Source: "all"}); err != nil {
		t.Fatal(err)
	}
	s.Select(api.SelectRequest{Group: "Proxy", Member: "a-1"})
	if ch, _ := s.SetLinesFrom(api.LinesFromRequest{Source: "subscription:b"}); ch.SummaryArgs["node"] != "b-1" {
		t.Fatalf("to b: %+v", ch)
	}
	// Removing the current subscription switches to the next one.
	if _, err := s.RemoveSubscription(api.NamesRequest{Names: []string{"b"}}); err != nil {
		t.Fatal(err)
	}
	if s.prof.LinesFrom != "subscription:a" || s.prof.ActiveSubscription != "a" {
		t.Fatalf("after removal: lines_from %q active %q", s.prof.LinesFrom, s.prof.ActiveSubscription)
	}
	// Kept in the profile.
	if _, err := s.SetLinesFrom(api.LinesFromRequest{Source: "subscription:a"}); err != nil {
		t.Fatal(err)
	}
	p, err := profile.Load(s.profilePath())
	if err != nil || p.LinesFrom != "subscription:a" {
		t.Fatalf("saved profile: %q %v", p.LinesFrom, err)
	}
}
