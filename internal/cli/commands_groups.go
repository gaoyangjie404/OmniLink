package cli

import (
	"context"
	"fmt"
	"github.com/chenhg5/linker/internal/api"
	"github.com/chenhg5/linker/internal/core"
	"github.com/chenhg5/linker/internal/profile"
	"gopkg.in/yaml.v3"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

func groupCommands() []*Command {
	return []*Command{
		{
			Noun: "group", Verb: "list", Summary: "list policy groups with their members and current choice",
			Run: get[[]core.GroupState]("/v1/groups"), Human: humanGroups,
		},
		{
			Noun: "group", Verb: "set", DryRun: true,
			Summary: "add a policy group or replace the one with this name: select, url-test (fastest), fallback, load-balance or smart (best recent results); saves a recovery point first",
			Flags: []FlagSpec{
				{Name: "name", Kind: KindString, Required: true, Usage: "group name"},
				{Name: "type", Kind: KindString, Required: true, Usage: "select, url-test, fallback, load-balance or smart", Enum: []string{"select", "url-test", "fallback", "load-balance", "smart"}},
				{Name: "proxies", Kind: KindStrings, Usage: "members: nodes, groups, DIRECT or REJECT (repeat or comma-separate)"},
				{Name: "use", Kind: KindStrings, Usage: "add every node of these subscriptions"},
				{Name: "filter", Kind: KindString, Usage: "with --use: keep only nodes whose name matches this regex"},
				{Name: "include-all", Kind: KindBool, Usage: "add every node"},
				{Name: "country", Kind: KindString, Usage: "add every node that exits in this country (ISO code, as measured)"},
				{Name: "strategy", Kind: KindString, Usage: "load-balance: round-robin (default) or consistent-hashing", Enum: []string{"round-robin", "consistent-hashing"}},
				{Name: "url", Kind: KindString, Usage: "url-test, fallback, load-balance, smart: health check URL"},
				{Name: "interval", Kind: KindString, Usage: "health check interval, e.g. 5m"},
				{Name: "timeout", Kind: KindInt, Usage: "fallback, smart: milliseconds one health check may take (default 5000)"},
			},
			Example: "linker group set --name Balance --type load-balance --proxies hk-01,jp-01 --strategy consistent-hashing",
			Run: func(ctx context.Context, e *Env) (any, error) {
				var members []string
				for _, p := range e.Strs("proxies") {
					for _, m := range strings.Split(p, ",") {
						if m = strings.TrimSpace(m); m != "" {
							members = append(members, m)
						}
					}
				}
				g := profile.Group{Name: e.Str("name"), Type: e.Str("type"), Proxies: members, Use: e.Strs("use"), Filter: e.Str("filter"),
					IncludeAll: e.Bool("include-all"), Country: e.Str("country"), Strategy: e.Str("strategy"), URL: e.Str("url"), Interval: e.Str("interval"), Timeout: e.Int("timeout")}
				return do[api.Change](ctx, e, http.MethodPost, "/v1/groups/set", api.GroupSet{Group: g, DryRun: dry(e)})
			},
			Human: humanChange,
		},
		{
			Noun: "group", Verb: "probe", DryRun: true,
			Summary: "for one site, time a TLS handshake through every member of a smart (Auto) group, next to the member Auto uses for it now and why; records nothing",
			Flags: []FlagSpec{
				{Name: "group", Kind: KindString, Required: true, Usage: "a smart group"},
				{Name: "dest", Kind: KindString, Required: true, Usage: "host:port (port 80: an HTTP HEAD answer is timed instead)"},
			},
			Example:  "linker group probe --group Auto --dest example.com:443",
			Examples: []string{"linker group probe --group Auto --dest example.com:443 --dry-run"},
			Run: func(ctx context.Context, e *Env) (any, error) {
				return do[api.GroupProbe](ctx, e, http.MethodPost, "/v1/groups/probe", api.GroupProbeRequest{Group: e.Str("group"), Dest: e.Str("dest"), DryRun: dry(e)})
			},
			Human: humanGroupProbe,
		},
		{
			Noun: "group", Verb: "remove", DryRun: true,
			Summary: "remove a policy group; refused, listing them, while other groups, chains, rules or network policies still use it",
			Flags:   []FlagSpec{{Name: "name", Kind: KindString, Required: true, Usage: "group name"}},
			Run: func(ctx context.Context, e *Env) (any, error) {
				return do[api.Change](ctx, e, http.MethodPost, "/v1/groups/remove", api.GroupRemove{Name: e.Str("name"), DryRun: dry(e)})
			},
			Human: humanChange,
		},
		{
			Noun: "listener", Verb: "list", Summary: "list listeners (extra local proxy ports with their own rules or policy); passwords hidden",
			Flags: []FlagSpec{{Name: "secrets", Kind: KindBool, Usage: "include the users' passwords"}},
			Run: func(ctx context.Context, e *Env) (any, error) {
				path := "/v1/listeners"
				if e.Bool("secrets") {
					path += "?secrets=true"
				}
				return do[api.ListenerList](ctx, e, http.MethodGet, path, nil)
			},
			Human: humanListeners,
		},
		{
			Noun: "listener", Verb: "add", DryRun: true,
			Summary: "add a listener, or replace the one with this name: a local port (mixed, socks or http) whose connections use a sub-rule table (--rules), one policy (--policy) or, with neither, the main rules; saves a recovery point first",
			Flags: []FlagSpec{
				{Name: "name", Kind: KindString, Required: true, Usage: "listener name (letters, digits, - or _); IN-NAME rules use it"},
				{Name: "type", Kind: KindString, Default: "mixed", Usage: "mixed (HTTP and SOCKS5), socks or http", Enum: profile.ListenerTypes},
				{Name: "listen", Kind: KindString, Required: true, Usage: "address:port; 127.0.0.1:7920 for this computer, 0.0.0.0:7920 to let other devices use it"},
				{Name: "rules", Kind: KindString, Usage: "a sub-rule table (sub_rules in the profile); without a MATCH it falls back to the main rules"},
				{Name: "policy", Kind: KindString, Usage: "send every connection to this node, group, DIRECT or REJECT"},
				{Name: "user", Kind: KindString, Usage: "ask for this username (with --password)"},
				{Name: "password", Kind: KindString, Usage: "the user's password"},
			},
			Example:  "linker listener add --name work --listen 127.0.0.1:7920 --rules work",
			Examples: []string{"linker listener add --name game --type socks --listen 0.0.0.0:7921 --policy Auto --user me --password secret --dry-run"},
			Run: func(ctx context.Context, e *Env) (any, error) {
				l := profile.Listener{Name: e.Str("name"), Type: e.Str("type"), Listen: e.Str("listen"), Rules: e.Str("rules"), Policy: e.Str("policy")}
				if u, pw := e.Str("user"), e.Str("password"); u != "" || pw != "" {
					if u == "" || pw == "" {
						return nil, &api.Error{Code: api.CodeBadRequest, Message: "pass both --user and --password"}
					}
					l.Users = []profile.ListenerUser{{Username: u, Password: pw}}
				}
				return do[api.Change](ctx, e, http.MethodPost, "/v1/listeners/set", api.ListenerSet{Listener: l, DryRun: dry(e)})
			},
			Human: humanChange,
		},
		{
			Noun: "listener", Verb: "remove", DryRun: true,
			Summary: "remove a listener; refused, listing them, while IN-NAME rules still name it",
			Flags:   []FlagSpec{{Name: "name", Kind: KindString, Required: true, Usage: "listener name"}},
			Run: func(ctx context.Context, e *Env) (any, error) {
				return do[api.Change](ctx, e, http.MethodPost, "/v1/listeners/remove", api.ListenerRemove{Name: e.Str("name"), DryRun: dry(e)})
			},
			Human: humanChange,
		},
		{
			Noun: "subrule", Verb: "list", Summary: "list sub-rule tables (named rule tables that listeners and SUB-RULE rules use) with their rules and users",
			Run: get[[]api.SubRuleTable]("/v1/sub-rules"), Human: humanSubRules,
		},
		{
			Noun: "subrule", Verb: "set", DryRun: true,
			Summary: "add a sub-rule table or replace its rules (in the syntax of rules; without a final MATCH, what it does not match falls back to the main rules); saves a recovery point first",
			Flags: []FlagSpec{
				{Name: "name", Kind: KindString, Required: true, Usage: "table name (letters, digits, - or _)"},
				{Name: "rule", Kind: KindStrings, Usage: "a rule line, in order (repeatable)"},
				{Name: "file", Kind: KindString, Usage: "rule lines, one per line (- for stdin); instead of --rule"},
			},
			Example:  "linker subrule set --name work --rule DOMAIN-SUFFIX,corp.example.com,DIRECT --rule MATCH,Proxy --dry-run",
			Examples: []string{"linker subrule set --name work --file work-rules.txt"},
			Run: func(ctx context.Context, e *Env) (any, error) {
				rules := e.Strs("rule")
				if e.Str("file") != "" {
					text, err := readInput(e, "file", "")
					if err != nil {
						return nil, err
					}
					rules = append(rules, strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")...)
				}
				return do[api.Change](ctx, e, http.MethodPost, "/v1/sub-rules/set", api.SubRuleSet{Name: e.Str("name"), Rules: rules, DryRun: dry(e)})
			},
			Human: humanChange,
		},
		{
			Noun: "subrule", Verb: "remove", DryRun: true,
			Summary: "remove a sub-rule table; refused, listing them, while listeners or SUB-RULE rules still use it",
			Flags:   []FlagSpec{{Name: "name", Kind: KindString, Required: true, Usage: "table name"}},
			Run: func(ctx context.Context, e *Env) (any, error) {
				return do[api.Change](ctx, e, http.MethodPost, "/v1/sub-rules/remove", api.SubRuleRemove{Name: e.Str("name"), DryRun: dry(e)})
			},
			Human: humanChange,
		},
		{
			Noun: "override", Verb: "list", Summary: "list overrides (your changes to subscription nodes, groups and rules, kept through updates and imports): scope, on/off, warnings",
			Flags: []FlagSpec{{Name: "secrets", Kind: KindBool, Usage: "include the secrets of nodes overrides add, and header values"}},
			Run: func(ctx context.Context, e *Env) (any, error) {
				q := ""
				if e.Bool("secrets") {
					q = "?secrets=true"
				}
				return get[api.OverrideList]("/v1/overrides"+q)(ctx, e)
			},
			Human: humanOverrides,
		},
		{
			Noun: "override", Verb: "set", DryRun: true,
			Summary: "add an override, or replace the one with this name; --file takes one override in YAML (name, scope, nodes, groups, rules), the flags build a simple one. Saves a recovery point first; shows what changes",
			Flags: []FlagSpec{
				{Name: "file", Kind: KindString, Usage: "one override in YAML or JSON ('-' for stdin)"},
				{Name: "name", Kind: KindString, Usage: "override name (with the flags below, or to rename what --file has)"},
				{Name: "scope", Kind: KindString, Usage: "all (default) or subscription:<name>"},
				{Name: "rule-prepend", Kind: KindStrings, Usage: "rules before your own (repeatable)"},
				{Name: "rule-append", Kind: KindStrings, Usage: "rules before the final MATCH (repeatable)"},
				{Name: "rule-delete", Kind: KindStrings, Usage: "rules of yours to remove, whole lines (repeatable)"},
				{Name: "node-remove", Kind: KindStrings, Usage: "regular expressions on node names to remove (repeatable)"},
			},
			Example: `linker override set --name Mine --rule-prepend "PROCESS-NAME,Zoom,DIRECT" --dry-run`,
			Run: func(ctx context.Context, e *Env) (any, error) {
				var o profile.Override
				if e.Str("file") != "" {
					text, err := readInput(e, "file", "")
					if err != nil {
						return nil, err
					}
					dec := yaml.NewDecoder(strings.NewReader(text))
					dec.KnownFields(true) // a misspelt key is an error, not an empty override
					if err := dec.Decode(&o); err != nil {
						return nil, &api.Error{Code: api.CodeBadRequest, Message: "override file: " + err.Error(), Suggestion: "give one override: name, scope, nodes, groups, rules"}
					}
				}
				if n := e.Str("name"); n != "" {
					o.Name = n
				}
				if sc := e.Str("scope"); sc != "" {
					o.Scope = sc
				}
				if p, a, d := e.Strs("rule-prepend"), e.Strs("rule-append"), e.Strs("rule-delete"); len(p)+len(a)+len(d) > 0 {
					if o.Rules == nil {
						o.Rules = &profile.OverrideRules{}
					}
					o.Rules.Prepend = append(o.Rules.Prepend, p...)
					o.Rules.Append = append(o.Rules.Append, a...)
					o.Rules.Delete = append(o.Rules.Delete, d...)
				}
				if rm := e.Strs("node-remove"); len(rm) > 0 {
					if o.Nodes == nil {
						o.Nodes = &profile.OverrideNodes{}
					}
					o.Nodes.Remove = append(o.Nodes.Remove, rm...)
				}
				if o.Name == "" {
					return nil, &api.Error{Code: api.CodeBadRequest, Message: "give the override a name", Suggestion: "--name, or name: in --file"}
				}
				return do[api.OverrideChange](ctx, e, http.MethodPost, "/v1/overrides/set", api.OverrideSet{Override: o, DryRun: dry(e)})
			},
			Human: humanOverrideChange,
		},
		{
			Noun: "override", Verb: "enable", DryRun: true, Summary: "switch an override on",
			Flags: []FlagSpec{{Name: "name", Kind: KindString, Required: true, Usage: "override name"}},
			Run: func(ctx context.Context, e *Env) (any, error) {
				return do[api.OverrideChange](ctx, e, http.MethodPost, "/v1/overrides/enable", api.OverrideEnable{Name: e.Str("name"), Enabled: true, DryRun: dry(e)})
			},
			Human: humanOverrideChange,
		},
		{
			Noun: "override", Verb: "disable", DryRun: true, Summary: "switch an override off (it is kept)",
			Flags: []FlagSpec{{Name: "name", Kind: KindString, Required: true, Usage: "override name"}},
			Run: func(ctx context.Context, e *Env) (any, error) {
				return do[api.OverrideChange](ctx, e, http.MethodPost, "/v1/overrides/enable", api.OverrideEnable{Name: e.Str("name"), DryRun: dry(e)})
			},
			Human: humanOverrideChange,
		},
		{
			Noun: "override", Verb: "remove", DryRun: true, Summary: "remove an override",
			Flags: []FlagSpec{{Name: "name", Kind: KindString, Required: true, Usage: "override name"}},
			Run: func(ctx context.Context, e *Env) (any, error) {
				return do[api.OverrideChange](ctx, e, http.MethodPost, "/v1/overrides/remove", api.OverrideName{Name: e.Str("name"), DryRun: dry(e)})
			},
			Human: humanOverrideChange,
		},
		{
			Noun: "override", Verb: "move", DryRun: true, Summary: "put an override at another position (overrides apply in order, the first first)",
			Flags: []FlagSpec{
				{Name: "name", Kind: KindString, Required: true, Usage: "override name"},
				{Name: "to", Kind: KindInt, Required: true, Usage: "new position, 0 for first"},
			},
			Run: func(ctx context.Context, e *Env) (any, error) {
				return do[api.OverrideChange](ctx, e, http.MethodPost, "/v1/overrides/move", api.OverrideMove{Name: e.Str("name"), To: e.Int("to"), DryRun: dry(e)})
			},
			Human: humanOverrideChange,
		},
		{
			Noun: "override", Verb: "import-cvr", DryRun: true,
			Summary: "turn a Clash Verge Rev override file (rules, proxies or proxy-groups sequence file, or a Merge file) into one override; lists what it skips and why. Saves a recovery point first; preview with --dry-run",
			Flags: []FlagSpec{
				{Name: "file", Kind: KindString, Required: true, Usage: "the CVR file ('-' for stdin)"},
				{Name: "kind", Kind: KindString, Usage: "rules, proxies, groups or merge (default: told from the file)"},
				{Name: "name", Kind: KindString, Usage: "override name (default: the file name; an override with this name is replaced)"},
				{Name: "scope", Kind: KindString, Usage: "all (default) or subscription:<name>"},
			},
			Example: `linker override import-cvr --file Rules.yaml --kind rules --dry-run`,
			Run: func(ctx context.Context, e *Env) (any, error) {
				text, err := readInput(e, "file", "")
				if err != nil {
					return nil, err
				}
				name := e.Str("name")
				if f := e.Str("file"); name == "" && f != "-" {
					name = strings.TrimSuffix(filepath.Base(f), filepath.Ext(f))
					for len(name) > 64 { // names are at most 64 bytes; cut at a character
						_, size := utf8.DecodeLastRuneInString(name)
						name = name[:len(name)-size]
					}
				}
				return do[api.OverrideCVRResult](ctx, e, http.MethodPost, "/v1/overrides/import-cvr", api.OverrideImportCVR{YAML: text, Kind: e.Str("kind"), Name: name, Scope: e.Str("scope"), DryRun: dry(e)})
			},
			Human: func(w io.Writer, v any) {
				r := v.(api.OverrideCVRResult)
				humanOverrideChange(w, r.OverrideChange)
				for _, rs := range r.RuleSets {
					fmt.Fprintf(w, "  + rule list %s\n", rs.Name)
				}
				for _, sk := range r.Skipped {
					fmt.Fprintf(w, "  skipped %s: %s\n", sk.Item, sk.Reason)
				}
			},
		},
		{
			Noun: "group", Verb: "select", Summary: "pick the member a select group uses (live, persisted)", DryRun: true,
			Flags: []FlagSpec{
				{Name: "group", Kind: KindString, Required: true, Usage: "group name"},
				{Name: "member", Kind: KindString, Required: true, Usage: "node, group or DIRECT"},
			},
			Example: `linker group select --group Proxy --member "HK 01"`,
			Run: func(ctx context.Context, e *Env) (any, error) {
				return do[api.Change](ctx, e, http.MethodPost, "/v1/groups/select", api.SelectRequest{Group: e.Str("group"), Member: e.Str("member"), DryRun: dry(e)})
			},
			Human: humanChange,
		},
	}
}
