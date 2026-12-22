package profile

import (
	"slices"
	"strings"
	"testing"

	"github.com/chenhg5/linker/internal/node"
)

const activeSubYAML = `
mode: rule
listen: 127.0.0.1:7890
global: b-1
active_subscription: a
lines_from: subscription:a
proxies:
  - {name: home, type: socks, server: 10.0.0.9, port: 1080}
subscriptions:
  - {name: a, url: https://a.example/sub}
  - {name: b, url: https://b.example/sub}
groups:
  - {name: Proxy, type: select, proxies: [Auto, DIRECT], include_all: true}
  - {name: Auto, type: url-test, include_all: true}
  - {name: OnlyB, type: select, proxies: [b-1]}
  - {name: Empty, type: select}
listeners:
  - {name: extra, type: mixed, listen: 127.0.0.1:7920, policy: b-1}
sub_rules:
  table:
    - DOMAIN,z.example,b-1
    - MATCH,Proxy
rules:
  - DOMAIN,x.example,b-1
  - DOMAIN,y.example,home
  - MATCH,Proxy
via: {a-1: b-1, a-2: a-1, home: a-1}
network_policies:
  - {name: pick-b, match: {ssid: [Home]}, select: {Proxy: b-1}}
  - {name: global-b, match: {ssid: [Work]}, mode: global, select: {Proxy: b-1}}
overrides:
  - name: For A
    scope: subscription:a
    nodes:
      add:
        - {name: a-extra, type: socks, server: 10.0.0.2, port: 1080}
  - name: Everywhere
    scope: all
    nodes:
      add:
        - {name: global-extra, type: socks, server: 10.0.0.3, port: 1080}
`

func activeSubNodes(name string) []node.Node {
	n := func(s string) node.Node { return node.Node{Name: s, Type: "socks", Server: "10.0.0.1", Port: 1080} }
	switch name {
	case "a":
		return []node.Node{n("a-1"), n("a-2")}
	case "b":
		return []node.Node{n("b-1")}
	}
	return nil
}

// The active subscription's nodes are the only ones in the resolved
// configuration: lines added by hand, the other subscription and global
// override additions are out, the active subscription's override
// additions are in, and references to excluded nodes follow.
func TestActiveSubscriptionResolve(t *testing.T) {
	p, err := Parse([]byte(activeSubYAML))
	if err != nil {
		t.Fatal(err)
	}
	r, err := p.Resolve(activeSubNodes)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, n := range r.Nodes {
		names = append(names, n.Name)
	}
	if !slices.Equal(names, []string{"a-1", "a-2", "a-extra"}) {
		t.Fatalf("nodes: %v", names)
	}
	if r.Sources["a-extra"] != "subscription:a" || len(r.Sources) != 3 {
		t.Fatalf("sources: %v", r.Sources)
	}
	if got := members(t, r, "Proxy"); !slices.Equal(got, []string{"Auto", "DIRECT", "a-1", "a-2", "a-extra"}) {
		t.Errorf("Proxy: %v", got)
	}
	if got := members(t, r, "Auto"); !slices.Equal(got, []string{"a-1", "a-2", "a-extra"}) {
		t.Errorf("Auto: %v", got)
	}
	// A group left with nothing of the active subscription rejects
	// rather than going direct.
	for _, name := range []string{"OnlyB", "Empty"} {
		if g, _ := r.Group(name); !slices.Equal(g.Members, []string{PolicyReject}) || g.Type != GroupSelect {
			t.Errorf("%s: %+v", name, g)
		}
	}
	// Rules, sub-rules, the listener and the global policy that named
	// an excluded node point at the main group.
	if r.Rules[0].Policy != "Proxy" || r.Rules[0].Line != "DOMAIN,x.example,Proxy" {
		t.Errorf("rule 0: %+v", r.Rules[0])
	}
	if r.Rules[1].Policy != "Proxy" {
		t.Errorf("rule 1: %+v", r.Rules[1])
	}
	if got := r.SubRules["table"][0]; got.Policy != "Proxy" || got.Line != "DOMAIN,z.example,Proxy" {
		t.Errorf("sub rule: %+v", got)
	}
	if r.Listeners[0].Policy != "Proxy" || r.Global != "Proxy" || r.GlobalPolicy() != "Proxy" {
		t.Errorf("listener/global: %q %q", r.Listeners[0].Policy, r.Global)
	}
	// Chains through an excluded node are dropped; the rest stay.
	if len(r.Chains) != 1 || r.Chains["a-2"] != "a-1" {
		t.Errorf("chains: %v", r.Chains)
	}
	// A network policy picking an excluded node loses the pick; one
	// left with nothing is dropped from the build.
	if len(r.NetworkPolicies) != 1 || r.NetworkPolicies[0].Name != "global-b" || len(r.NetworkPolicies[0].Select) != 0 {
		t.Errorf("network policies: %+v", r.NetworkPolicies)
	}
	// The saved profile still names the excluded nodes.
	if p.Global != "b-1" || p.Listeners[0].Policy != "b-1" || p.Rules[0] != "DOMAIN,x.example,b-1" || len(p.NetworkPolicies) != 2 {
		t.Errorf("profile mutated: global %q listener %q rule %q policies %d", p.Global, p.Listeners[0].Policy, p.Rules[0], len(p.NetworkPolicies))
	}

	// Without an active subscription everything is there, as before.
	p.ActiveSubscription, p.LinesFrom = "", ""
	r, err = p.Resolve(activeSubNodes)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Nodes) != 6 || r.Global != "b-1" || r.Rules[0].Policy != "b-1" {
		t.Fatalf("no active: %d nodes, global %q, rule %q", len(r.Nodes), r.Global, r.Rules[0].Policy)
	}
}

// A reference to a node that does not exist at all is still an error,
// even with an active subscription; an unknown active subscription
// limits nothing.
func TestActiveSubscriptionUnknownRefs(t *testing.T) {
	for _, mutate := range []func(*Profile){
		func(p *Profile) { p.Rules[0] = "DOMAIN,x.example,nope" },
		func(p *Profile) { p.Groups[2].Proxies = []string{"nope"} },
		func(p *Profile) { p.Via = map[string]string{"a-1": "nope"} },
		func(p *Profile) { p.Global = "nope" },
		func(p *Profile) { p.Listeners[0].Policy = "nope" },
	} {
		p, err := Parse([]byte(activeSubYAML))
		if err != nil {
			t.Fatal(err)
		}
		mutate(p)
		if _, err := p.Resolve(activeSubNodes); err == nil || !strings.Contains(err.Error(), "nope") {
			t.Errorf("want an error naming nope, got %v", err)
		}
	}
	p, err := Parse([]byte(activeSubYAML))
	if err != nil {
		t.Fatal(err)
	}
	p.ActiveSubscription, p.LinesFrom = "gone", ""
	r, err := p.Resolve(activeSubNodes)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Nodes) != 6 {
		t.Fatalf("unknown active limited nodes: %d", len(r.Nodes))
	}
}

// With no main group, a reference to an excluded node rejects.
func TestActiveSubscriptionNoMainGroup(t *testing.T) {
	p, err := Parse([]byte(`
mode: rule
listen: 127.0.0.1:7890
global: b-1
active_subscription: a
subscriptions:
  - {name: a, url: https://a.example/sub}
  - {name: b, url: https://b.example/sub}
groups:
  - {name: Auto, type: url-test, include_all: true}
rules:
  - DOMAIN,x.example,b-1
  - MATCH,Auto
`))
	if err != nil {
		t.Fatal(err)
	}
	r, err := p.Resolve(activeSubNodes)
	if err != nil {
		t.Fatal(err)
	}
	if r.Rules[0].Policy != PolicyReject || r.Global != PolicyReject {
		t.Fatalf("rule %q global %q, want REJECT", r.Rules[0].Policy, r.Global)
	}
}

// A file subscription needs no URL; a link subscription does.
func TestSubscriptionKinds(t *testing.T) {
	base := `
mode: rule
listen: 127.0.0.1:7890
groups:
  - {name: Proxy, type: select, include_all: true}
rules:
  - MATCH,Proxy
subscriptions:
`
	for _, c := range []struct {
		sub string
		ok  bool
	}{
		{"  - {name: f, kind: file, file_name: f.yaml}\n", true},
		{"  - {name: l, kind: link, url: https://a.example/sub}\n", true},
		{"  - {name: l, url: https://a.example/sub}\n", true},
		{"  - {name: l, kind: link}\n", false},
		{"  - {name: l}\n", false},
		{"  - {name: x, kind: carrier-pigeon, url: https://a.example/sub}\n", false},
	} {
		p, err := Parse([]byte(base + c.sub))
		if err != nil {
			t.Fatal(err)
		}
		_, err = p.Resolve(activeSubNodes)
		if c.ok && err != nil {
			t.Errorf("%s: %v", c.sub, err)
		}
		if !c.ok && err == nil {
			t.Errorf("%s: want an error", c.sub)
		}
	}
}
