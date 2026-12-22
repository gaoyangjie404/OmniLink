package cli

import (
	"strings"
	"testing"

	"github.com/chenhg5/linker/internal/api"
	"github.com/chenhg5/linker/internal/profile"
)

// sub list marks the active subscription and local files.
func TestSubListHuman(t *testing.T) {
	var list *Command
	for _, c := range subscriptionCommands() {
		if c.Verb == "list" {
			list = c
		}
	}
	if list == nil {
		t.Fatal("no sub list command")
	}
	var out strings.Builder
	list.Human(&out, []api.SubscriptionInfo{
		{Subscription: profile.Subscription{Name: "airport", URL: "https://x.example/…", Interval: "24h"}, Active: true, Nodes: 12},
		{Subscription: profile.Subscription{Name: "local", Kind: profile.SubscriptionFile, FileName: "local.yaml"}, Nodes: 3},
		{Subscription: profile.Subscription{Name: "spare", URL: "https://y.example/…"}, Nodes: 5},
	})
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 3 || !strings.HasPrefix(lines[0], "* airport") || strings.Contains(lines[0], "local file") {
		t.Fatalf("active line: %q", lines)
	}
	if !strings.Contains(lines[1], "local file (local.yaml)") || strings.Contains(lines[1], "manual") {
		t.Fatalf("file line: %q", lines[1])
	}
	if strings.HasPrefix(lines[2], "*") || !strings.Contains(lines[2], "manual") {
		t.Fatalf("spare line: %q", lines[2])
	}
}
