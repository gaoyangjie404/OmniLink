package cli

import (
	"context"
	"fmt"
	"github.com/chenhg5/linker/internal/api"
	"io"
	"net/http"
	"net/url"
	"strconv"
)

func networkRoutingCommands() []*Command {
	return []*Command{
		{
			Noun: "net", Verb: "audit", Summary: "read-only macOS tunnel, route and DNS audit with Linker's recovery record (redacted by default)",
			Flags: []FlagSpec{{Name: "target", Kind: KindStrings, Usage: "IP literal to inspect without sending traffic (repeatable, at most 16)"}, {Name: "redact", Kind: KindBool, Default: "true", Usage: "remove IPs, domains and service names for export; false exposes local network details"}},
			Run: func(ctx context.Context, e *Env) (any, error) {
				q := url.Values{}
				q.Set("redact", strconv.FormatBool(e.Bool("redact")))
				for _, ip := range e.Strs("target") {
					q.Add("target", ip)
				}
				return get[api.NetworkAudit]("/v1/net/audit?"+q.Encode())(ctx, e)
			},
			Human: func(w io.Writer, v any) {
				r := v.(api.NetworkAudit)
				fmt.Fprintf(w, "Network audit (%s, redacted=%t); observations do not certify connectivity\n", r.Platform, r.Redacted)
				for _, f := range r.Findings {
					fmt.Fprintf(w, "  %s: %s\n", f.Severity, f.Summary)
				}
				fmt.Fprintln(w, "Use --json for interfaces, routes, resolvers and change records.")
			},
		},
		{
			Noun: "net", Verb: "check",
			Summary: "is it this computer's network (Wi-Fi, mobile data) or the node? measures both and says which is unstable",
			Run: func(ctx context.Context, e *Env) (any, error) {
				return do[api.Diagnosis](ctx, e, http.MethodPost, "/v1/diagnose", struct{}{})
			},
			Human: func(w io.Writer, v any) {
				d := v.(api.Diagnosis)
				verdict := map[string]string{
					"ok":      "all good: the network and the node are steady",
					"local":   "this computer's network is unstable; switching nodes will not help, try another Wi-Fi",
					"line":    "the network is fine, the node is unstable; try another node",
					"offline": "no internet: this computer cannot reach anything",
					"off":     "the network is fine (Linker is off, so no node was checked)",
				}[d.Verdict]
				fmt.Fprintln(w, verdict)
				fmt.Fprintf(w, "  network: %d ms, jitter %d ms, lost %d/%d\n", d.Local.AvgMS, d.Local.JitterMS, d.Local.Lost, d.Local.Samples)
				if d.Line != nil {
					fmt.Fprintf(w, "  node %s: %d ms, jitter %d ms, lost %d/%d\n", d.Node, d.Line.AvgMS, d.Line.JitterMS, d.Line.Lost, d.Line.Samples)
				}
			},
		},
		{
			Noun: "net", Verb: "trace",
			Summary: "link diagnosis for one host: DNS, rule, group and node, exit, timings, failed connections and probes in the last 15 minutes",
			Flags: []FlagSpec{
				{Name: "host", Kind: KindString, Required: true, Usage: "domain, IP or URL, e.g. chatgpt.com"},
				{Name: "port", Kind: KindInt, Usage: "destination port (default 443, 80 for an http:// URL)"},
			},
			Example: "linker net trace --host chatgpt.com",
			Run: func(ctx context.Context, e *Env) (any, error) {
				return do[api.TraceResult](ctx, e, http.MethodPost, "/v1/trace", api.TraceRequest{Host: e.Str("host"), Port: e.Int("port")})
			},
			Human: func(w io.Writer, v any) {
				r := v.(api.TraceResult)
				fmt.Fprintf(w, "%s:%d via %s (%s) — %s\n", r.Host, r.Port, r.Via, r.Node, r.Verdict)
				if r.Rule != "" {
					fmt.Fprintf(w, "  rule: %s\n", r.Rule)
				}
				if r.DNS != nil {
					fmt.Fprintf(w, "  dns: %s via %s", r.DNS.Step, r.DNS.Server)
					if r.DNS.Address != "" {
						fmt.Fprintf(w, " (%s)", r.DNS.Address)
					}
					if r.DNS.FakeIP {
						fmt.Fprint(w, ", fake IP")
					}
					fmt.Fprintln(w)
				}
				if r.Exit != nil && r.Exit.IP != "" {
					fmt.Fprintf(w, "  exit: %s %s %s\n", r.Exit.IP, r.Exit.Country, r.Exit.City)
				}
				if r.Probe != nil {
					if r.Probe.OK {
						fmt.Fprintf(w, "  probe: HTTP %d in %d ms\n", r.Probe.Status, r.Probe.TotalMS)
					} else {
						fmt.Fprintf(w, "  probe: %s (%d ms)\n", r.Probe.Error, r.Probe.TotalMS)
					}
				}
				for _, f := range r.Failures {
					fmt.Fprintf(w, "  failed: %s via %s x%d (%s), fix: %s\n", f.Host, f.Via, f.Count, f.Error, f.Fix)
				}
			},
		},
		{
			Noun: "site", Verb: "check", Summary: "can Google, YouTube, ChatGPT, GitHub, Netflix, Baidu be opened through Linker right now",
			Run: func(ctx context.Context, e *Env) (any, error) {
				return do[[]api.SiteResult](ctx, e, http.MethodPost, "/v1/check", api.CheckRequest{})
			},
			Human: func(w io.Writer, v any) {
				for _, r := range v.([]api.SiteResult) {
					if r.OK {
						fmt.Fprintf(w, "✓ %-10s %5d ms  via %s\n", r.Name, r.MS, r.Via)
					} else {
						fmt.Fprintf(w, "✗ %-10s %s\n", r.Name, r.Error)
					}
				}
			},
		},
	}
}

func siteCommands() []*Command {
	return []*Command{
		{
			Noun: "site", Verb: "list",
			Summary: "how kinds of sites (AI, streaming, ...), your own sites, rule lists and everything else are routed",
			Run:     get[api.Sites]("/v1/sites"),
			Human: func(w io.Writer, v any) {
				x := v.(api.Sites)
				route := func(r api.SiteRoute) string {
					if r.Policy != "" && r.Route != r.Policy {
						return r.Route + " (" + r.Policy + ")"
					}
					return r.Route
				}
				fmt.Fprintln(w, "categories:")
				for _, c := range x.Categories {
					fmt.Fprintf(w, "  %-10s %s\n", c.ID, route(c.SiteRoute))
				}
				if len(x.Sites) > 0 {
					fmt.Fprintln(w, "sites:")
					for _, st := range x.Sites {
						fmt.Fprintf(w, "  %-28s %s\n", st.Domain, route(st.SiteRoute))
					}
				}
				if len(x.Lists) > 0 {
					fmt.Fprintln(w, "rule lists:")
					for _, l := range x.Lists {
						state := fmt.Sprintf("%d rules", l.Rules)
						if l.Error != "" {
							state = "error: " + l.Error
						} else if l.UpdatedAt.IsZero() {
							state = "not downloaded yet"
						}
						fmt.Fprintf(w, "  %-20s %-22s %s\n", l.Name, route(l.SiteRoute), state)
					}
				}
				fmt.Fprintf(w, "everything else: %s\n", route(x.Final))
			},
		},
		{
			Noun: "site", Verb: "route", DryRun: true,
			Summary: "set how a category, a site, a rule list or everything else goes (one of --category, --domain, --list, --final)",
			Flags: []FlagSpec{
				{Name: "category", Kind: KindString, Usage: "ai, google, streaming, social, telegram, github, microsoft, apple, games, ads or cn", Enum: siteCategories()},
				{Name: "domain", Kind: KindString, Usage: "a site such as openai.com (its subdomains too), or a pasted URL"},
				{Name: "exact", Kind: KindBool, Usage: "with --domain: only this exact name, not subdomains"},
				{Name: "list", Kind: KindString, Usage: "a rule list name from `linker site list`"},
				{Name: "final", Kind: KindBool, Usage: "everything no other rule matches"},
				{Name: "via", Kind: KindString, Required: true, Usage: "proxy (home page choice), auto, a country code such as US, node:<name>, direct, reject, or off (remove the rule)"},
				{Name: "for", Kind: KindString, Usage: "temporary: for how long (30m, 2h, 1d); undone by itself, without changing your rules"},
				{Name: "until", Kind: KindString, Usage: "temporary: until this time (RFC 3339, e.g. 2026-12-01T23:59:00+08:00)"},
			},
			Example: "linker site route --category ai --via US",
			Run: func(ctx context.Context, e *Env) (any, error) {
				return do[api.Change](ctx, e, http.MethodPost, "/v1/sites/route", api.SiteRouteRequest{
					Category: e.Str("category"), Domain: e.Str("domain"), Exact: e.Bool("exact"), List: e.Str("list"),
					Final: e.Bool("final"), Via: e.Str("via"), DryRun: dry(e), Temporary: api.Temporary{For: e.Str("for"), Until: e.Str("until")}})
			},
			Human: humanChange,
		},
	}
}
