package cli

import (
	"context"
	"fmt"
	"github.com/chenhg5/linker/internal/api"
	"github.com/chenhg5/linker/internal/profile"
	"github.com/chenhg5/linker/internal/route"
	"io"
	"net/http"
)

func ruleCommands() []*Command {
	return []*Command{
		{
			Noun: "rulelist", Verb: "add", DryRun: true,
			Summary: "subscribe to a rule list (Surge RULE-SET or DOMAIN-SET list, Clash rule-provider, sing-box rule set); it updates daily",
			Flags: []FlagSpec{
				{Name: "url", Kind: KindString, Usage: "the list's address; - reads it from stdin; required unless --url-file"},
				urlFlags[0],
				{Name: "name", Kind: KindString, Usage: "default: taken from the address"},
				{Name: "via", Kind: KindString, Default: "proxy", Usage: "where matches go: proxy, auto, a country code, node:<name>, direct or reject"},
				{Name: "interval", Kind: KindString, Usage: "how often to update, e.g. 12h (default 24h)"},
			},
			Example: "linker rulelist add --url https://example.com/OpenAI.list --via US",
			Run: func(ctx context.Context, e *Env) (any, error) {
				u, err := urlInput(e, true)
				if err != nil {
					return nil, err
				}
				return do[api.Change](ctx, e, http.MethodPost, "/v1/rulelists", api.RuleListAdd{
					URL: u, Name: e.Str("name"), Via: e.Str("via"), Interval: e.Str("interval"), DryRun: dry(e)})
			},
			Human: humanChange,
		},
		{
			Noun: "ruleset", Verb: "list", Summary: "rule sets and GeoIP/GeoSite data Linker downloads: source, last update, size, last error",
			Run: func(ctx context.Context, e *Env) (any, error) {
				return get[api.RuleSetList]("/v1/rulesets")(ctx, e)
			},
			Human: humanRuleSets,
		},
		{
			Noun: "ruleset", Verb: "update", DryRun: true,
			Summary: "download rule sets and GeoIP/GeoSite data now (all when no --name); a failed download keeps the copy from before",
			Flags:   []FlagSpec{{Name: "name", Kind: KindStrings, Usage: "a name from `linker ruleset list`: a rule list, AS<number>, geoip-<country> or geosite-<category>"}},
			Example: "linker ruleset update --name geoip-cn --dry-run",
			Run: func(ctx context.Context, e *Env) (any, error) {
				return do[api.RuleSetUpdateResult](ctx, e, http.MethodPost, "/v1/rulesets/update", api.RuleSetUpdate{Names: e.Strs("name"), DryRun: dry(e)})
			},
			Human: humanRuleSetUpdate,
		},
		{
			Noun: "rulelist", Verb: "update", Summary: "download rule lists now (all when no --name)",
			Flags: []FlagSpec{{Name: "name", Kind: KindStrings, Usage: "rule list name"}},
			Run: func(ctx context.Context, e *Env) (any, error) {
				return do[[]api.RuleListUpdateResult](ctx, e, http.MethodPost, "/v1/rulelists/update", api.NamesRequest{Names: e.Strs("name")})
			},
		},
		{
			Noun: "rulelist", Verb: "remove", Summary: "remove rule lists and their rules", DryRun: true,
			Flags: []FlagSpec{{Name: "name", Kind: KindStrings, Required: true, Usage: "rule list name"}},
			Run: func(ctx context.Context, e *Env) (any, error) {
				return do[api.Change](ctx, e, http.MethodPost, "/v1/rulelists/remove", api.NamesRequest{Names: e.Strs("name"), DryRun: dry(e)})
			},
			Human: humanChange,
		},
		{
			Noun: "rule", Verb: "list", Summary: "list rules in match order", Run: get[api.RuleList]("/v1/rules"), Human: humanRules,
		},
		{
			Noun: "rule", Verb: "types", Summary: "list rule types, and the policies and rule sets rules can name",
			Run: get[api.RuleTypes]("/v1/rules/types"), Human: humanRuleTypes,
		},
		{
			Noun: "rule", Verb: "check", Summary: "check a rule's syntax, policy and rule sets without saving it",
			Flags: []FlagSpec{
				{Name: "rule", Kind: KindString, Required: true, Usage: "rule text, e.g. DOMAIN-SUFFIX,openai.com,Proxy"},
				{Name: "index", Kind: KindInt, Default: "-1", Usage: "check it as a replacement for this rule"},
			},
			Example: `linker rule check --rule "AND,((DOMAIN-SUFFIX,example.com),(NETWORK,udp)),REJECT"`,
			Run: func(ctx context.Context, e *Env) (any, error) {
				req := api.RuleCheck{Rule: e.Str("rule")}
				if i := e.Int("index"); i >= 0 {
					req.Index = &i
				}
				v, err := do[api.RuleCheckResult](ctx, e, http.MethodPost, "/v1/rules/check", req)
				if err != nil {
					return nil, err
				}
				if res := v.(api.RuleCheckResult); !res.OK {
					return nil, &api.Error{Code: api.CodeBadRequest, Message: res.Error, Suggestion: res.Suggestion}
				}
				return v, nil
			},
			Human: func(w io.Writer, v any) { fmt.Fprintf(w, "ok  %s\n", v.(api.RuleCheckResult).Rule.Line) },
		},
		{
			Noun: "rule", Verb: "set", Summary: "replace the rule at an index (the final MATCH rule can change its policy)", DryRun: true,
			Flags: []FlagSpec{
				{Name: "index", Kind: KindInt, Default: "-1", Usage: "rule index from `linker rule list`"},
				{Name: "rule", Kind: KindString, Required: true, Usage: "new rule text"},
			},
			Example: `linker rule set --index 3 --rule "DOMAIN-SUFFIX,openai.com,US"`,
			Run: func(ctx context.Context, e *Env) (any, error) {
				i := e.Int("index")
				if i < 0 {
					return nil, &api.Error{Code: api.CodeBadRequest, Message: "pass --index", Suggestion: "`linker rule list` shows indexes"}
				}
				return do[api.Change](ctx, e, http.MethodPost, "/v1/rules/update", api.RuleUpdate{Index: i, Rule: e.Str("rule"), DryRun: dry(e)})
			},
			Human: humanChange,
		},
		{
			Noun: "rule", Verb: "add", Summary: "insert a rule (default: top, after device rules, so it wins)", DryRun: true,
			Flags: []FlagSpec{
				{Name: "rule", Kind: KindString, Required: true, Usage: "TYPE,VALUE,POLICY e.g. PROCESS-NAME,Cursor,US"},
				{Name: "position", Kind: KindInt, Default: "0", Usage: "index to insert at; -1 = just before MATCH"},
				{Name: "ttl", Kind: KindString, Usage: "temporary: for how long (30m, 2h, 1d); goes before your rules and is undone by itself"},
				{Name: "until", Kind: KindString, Usage: "temporary: until this time (RFC 3339)"},
			},
			Example: `linker rule add --rule "DOMAIN-SUFFIX,anthropic.com,US" --ttl 2h`,
			Run: func(ctx context.Context, e *Env) (any, error) {
				return do[api.Change](ctx, e, http.MethodPost, "/v1/rules/add", api.RuleAdd{Rule: e.Str("rule"), Position: e.Int("position"), DryRun: dry(e),
					Temporary: api.Temporary{For: e.Str("ttl"), Until: e.Str("until")}})
			},
			Human: humanChange,
		},
		{
			Noun: "rule", Verb: "move", Summary: "reorder rules: earlier rules win", DryRun: true,
			Flags: []FlagSpec{
				{Name: "from", Kind: KindInt, Default: "-1", Usage: "current index (from `linker rule list`)"},
				{Name: "to", Kind: KindInt, Default: "-1", Usage: "new index"},
			},
			Example: "linker rule move --from 5 --to 0",
			Run: func(ctx context.Context, e *Env) (any, error) {
				return do[api.Change](ctx, e, http.MethodPost, "/v1/rules/move", api.RuleMove{From: e.Int("from"), To: e.Int("to"), DryRun: dry(e)})
			},
			Human: humanChange,
		},
		{
			Noun: "rule", Verb: "remove", Summary: "remove a rule by its text or index", DryRun: true,
			Flags: []FlagSpec{
				{Name: "rule", Kind: KindString, Usage: "exact rule text"},
				{Name: "index", Kind: KindInt, Default: "-1", Usage: "rule index from `linker rule list`"},
			},
			Run: func(ctx context.Context, e *Env) (any, error) {
				req := api.RuleRemove{Rule: e.Str("rule"), DryRun: dry(e)}
				if i := e.Int("index"); i >= 0 {
					req.Index = &i
				} else if req.Rule == "" {
					return nil, &api.Error{Code: api.CodeBadRequest, Message: "pass --rule or --index"}
				}
				return do[api.Change](ctx, e, http.MethodPost, "/v1/rules/remove", req)
			},
			Human: humanChange,
		},
		{
			Noun: "route", Verb: "explain", Summary: "show which rule, group and node a request would use, and why",
			Flags: []FlagSpec{
				{Name: "host", Kind: KindString, Required: true, Usage: "domain or IP"},
				{Name: "port", Kind: KindInt, Usage: "destination port"},
				{Name: "src-port", Kind: KindInt, Usage: "client source port"},
				{Name: "protocol", Kind: KindString, Usage: "sniffed HTTP, HTTPS (TLS) or QUIC"},
				{Name: "network", Kind: KindString, Usage: "tcp or udp", Enum: []string{"tcp", "udp"}},
				{Name: "process", Kind: KindString, Usage: "process name or path"},
				{Name: "user", Kind: KindString, Usage: "browser-profile proxy username"},
				{Name: "listener", Kind: KindString, Usage: "the listener the request comes in on (default: the main port)"},
				{Name: "in-port", Kind: KindInt, Usage: "the local port the request comes in on (a listener's or Linker's own)"},
				{Name: "ip", Kind: KindStrings, Usage: "resolved IP of host (instead of --resolve)"},
				{Name: "resolve", Kind: KindBool, Usage: "resolve host with the system resolver for IP rules"},
				{Name: "verbose", Kind: KindBool, Usage: "show every rule checked"},
			},
			Example: "linker route explain --host api.openai.com --process Cursor",
			Run: func(ctx context.Context, e *Env) (any, error) {
				req := api.ExplainRequest{
					Request: route.Request{Host: e.Str("host"), Port: e.Int("port"), Network: e.Str("network"),
						Process: e.Str("process"), User: e.Str("user"), IPs: e.Strs("ip"), SrcPort: e.Int("src-port"), Protocol: e.Str("protocol"),
						Listener: e.Str("listener"), InPort: e.Int("in-port")},
					Resolve: e.Bool("resolve"), Verbose: e.Bool("verbose"),
				}
				return do[route.Explanation](ctx, e, http.MethodPost, "/v1/route/explain", req)
			},
			Human: humanExplain,
		},
		{
			Noun: "dns", Verb: "show", Summary: "DNS settings: direct and remote resolvers, hosts, per-domain servers",
			Run: func(ctx context.Context, e *Env) (any, error) {
				var cur api.Settings
				if err := call(ctx, e, http.MethodGet, "/v1/settings", nil, &cur); err != nil {
					return nil, err
				}
				return dnsView{Direct: cur.DNSDirect, Remote: cur.DNSRemote, Hosts: cur.DNSHosts, Policy: cur.DNSPolicy}, nil
			},
			Human: humanDNS,
		},
		{
			Noun: "dns", Verb: "host-set", Summary: "map a name (or *.domain, +.domain) to IP addresses or to another domain", DryRun: true,
			Flags: []FlagSpec{
				{Name: "name", Kind: KindString, Required: true, Usage: "router.lan, *.dev.test (subdomains) or +.example.com (domain and subdomains)"},
				{Name: "value", Kind: KindStrings, Required: true, Usage: "IP address (repeatable) or one domain"},
			},
			Example: "linker dns host-set --name router.lan --value 192.168.1.1",
			Run: func(ctx context.Context, e *Env) (any, error) {
				// One entry, changed by the daemon: concurrent edits do not
				// undo each other.
				return do[api.Change](ctx, e, http.MethodPost, "/v1/dns/hosts/set", api.DNSHostSet{Name: e.Str("name"), Addresses: profile.HostValue(e.Strs("value")), DryRun: dry(e)})
			},
			Human: humanChange,
		},
		{
			Noun: "dns", Verb: "host-remove", Summary: "remove a hosts mapping", DryRun: true,
			Flags:   []FlagSpec{{Name: "name", Kind: KindString, Required: true, Usage: "the name as listed by `dns show`"}},
			Example: "linker dns host-remove --name router.lan",
			Run: func(ctx context.Context, e *Env) (any, error) {
				return do[api.Change](ctx, e, http.MethodPost, "/v1/dns/hosts/remove", api.DNSHostRemove{Name: e.Str("name"), DryRun: dry(e)})
			},
			Human: humanChange,
		},
		{
			Noun: "dns", Verb: "policy-add", Summary: "send queries for a domain suffix, a wildcard, RULE-SET:<name> or GEOSITE:<category> to a DNS server", DryRun: true,
			Flags: []FlagSpec{
				{Name: "match", Kind: KindString, Required: true, Usage: "corp.example.com, a wildcard (www.*.corp.example.com: each * is one label), RULE-SET:<name> or GEOSITE:<category>"},
				{Name: "server", Kind: KindString, Required: true, Usage: "10.0.0.53, tls://1.1.1.1, https://.../dns-query, system, direct or remote"},
			},
			Example: "linker dns policy-add --match corp.example.com --server 10.0.0.53",
			Run: func(ctx context.Context, e *Env) (any, error) {
				return editDNS(ctx, e, func(s *api.Settings) error {
					pol := profile.DNSPolicy{Match: profile.NormalizeDNSMatch(e.Str("match")), Server: e.Str("server")}
					for i, p := range s.DNSPolicy {
						if p.Match == pol.Match {
							s.DNSPolicy[i] = pol // replace in place, keeping the order
							return nil
						}
					}
					s.DNSPolicy = append(s.DNSPolicy, pol)
					return nil
				})
			},
			Human: humanChange,
		},
		{
			Noun: "dns", Verb: "policy-remove", Summary: "remove a per-domain DNS server", DryRun: true,
			Flags:   []FlagSpec{{Name: "match", Kind: KindString, Required: true, Usage: "the match as listed by `dns show`"}},
			Example: "linker dns policy-remove --match corp.example.com",
			Run: func(ctx context.Context, e *Env) (any, error) {
				return editDNS(ctx, e, func(s *api.Settings) error {
					m := profile.NormalizeDNSMatch(e.Str("match"))
					for i, p := range s.DNSPolicy {
						if p.Match == m {
							s.DNSPolicy = append(s.DNSPolicy[:i:i], s.DNSPolicy[i+1:]...)
							return nil
						}
					}
					return &api.Error{Code: api.CodeNotFound, Message: fmt.Sprintf("no dns policy for %q", m), Suggestion: "run `linker dns show`"}
				})
			},
			Human: humanChange,
		},
		{
			Noun: "dns", Verb: "query", Summary: "show which DNS server answers a name, what it answers and whether it is a fake IP",
			Flags: []FlagSpec{
				{Name: "name", Kind: KindString, Required: true, Usage: "domain to look up"},
				{Name: "type", Kind: KindString, Default: "A", Usage: "query type: A, AAAA, ..."},
			},
			Example: "linker dns query --name router.lan",
			Run: func(ctx context.Context, e *Env) (any, error) {
				return do[api.DNSQueryResult](ctx, e, http.MethodPost, "/v1/dns/query", api.DNSQuery{Name: e.Str("name"), Type: e.Str("type")})
			},
			Human: humanDNSQuery,
		},
	}
}
