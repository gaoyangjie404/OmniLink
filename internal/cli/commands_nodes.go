package cli

import (
	"context"
	"fmt"
	"github.com/chenhg5/linker/internal/api"
	"github.com/chenhg5/linker/internal/export"
	"io"
	"maps"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"
)

func nodeMutationCommands() []*Command {
	return []*Command{
		{
			Noun: "node", Verb: "list", Summary: "list nodes (secrets masked unless --secrets); --source, --q and --limit narrow a long list, and total counts the matches",
			Flags: []FlagSpec{
				{Name: "source", Kind: KindString, Usage: "only lines from here: manual (added by hand) or a subscription name"},
				{Name: "q", Kind: KindString, Usage: "only lines whose name contains this (any case)"},
				{Name: "limit", Kind: KindInt, Usage: "at most this many lines (0: all); truncated says some were left out"},
				{Name: "secrets", Kind: KindBool, Usage: "include passwords and UUIDs"},
			},
			Example: "linker node list --source airport --q JP --limit 20",
			Run: func(ctx context.Context, e *Env) (any, error) {
				q := url.Values{}
				if e.Bool("secrets") {
					q.Set("secrets", "true")
				}
				if src := nodeSource(e.Str("source")); src != "" {
					q.Set("source", src)
				}
				if v := e.Str("q"); v != "" {
					q.Set("q", v)
				}
				if n := e.Int("limit"); n != 0 {
					q.Set("limit", strconv.Itoa(n))
				}
				path := "/v1/nodes"
				if len(q) > 0 {
					path += "?" + q.Encode()
				}
				return do[api.NodeList](ctx, e, http.MethodGet, path, nil)
			},
			Human: humanNodes,
		},
		{
			Noun: "node", Verb: "share", Summary: "print a node's share link (secrets are placeholders unless --secrets)",
			Flags: []FlagSpec{
				{Name: "name", Kind: KindString, Required: true, Usage: "node name"},
				{Name: "secrets", Kind: KindBool, Usage: "include the password, UUID or key: anyone with the link can use the node"},
			},
			Example: "linker node share --name \"HK 01\"",
			Run: func(ctx context.Context, e *Env) (any, error) {
				q := url.Values{"name": {e.Str("name")}}
				if e.Bool("secrets") {
					q.Set("secrets", "true")
				}
				return do[api.NodeShare](ctx, e, http.MethodGet, "/v1/nodes/share?"+q.Encode(), nil)
			},
			Human: func(w io.Writer, v any) {
				r := v.(api.NodeShare)
				fmt.Fprintln(w, r.URI)
				if !r.Secrets {
					fmt.Fprintln(w, "note: secrets are placeholders; add --secrets for a link others can import")
				}
				for _, x := range r.Warnings {
					fmt.Fprintln(w, "note: "+x)
				}
			},
		},
		{
			Noun: "node", Verb: "export", Summary: "export nodes as Clash YAML, sing-box outbounds or a base64 link list (secrets are placeholders unless --secrets)", DryRun: true,
			Flags: []FlagSpec{
				{Name: "format", Kind: KindString, Required: true, Usage: "clash, singbox or links", Enum: []string{"clash", "singbox", "links"}},
				{Name: "name", Kind: KindStrings, Usage: "node to export (repeatable; default: every node)"},
				{Name: "secrets", Kind: KindBool, Usage: "include passwords, UUIDs and keys"},
				{Name: "output", Kind: KindString, Usage: "write the export to this file (mode 0600 with --secrets) instead of printing it"},
			},
			Example: "linker node export --format clash --output nodes.yaml",
			Run: func(ctx context.Context, e *Env) (any, error) {
				path := "/v1/nodes/export"
				if e.Bool("secrets") {
					path += "?secrets=true"
				}
				if out := e.Str("output"); out != "" {
					if err := checkOutputPath(out); err != nil {
						return nil, err
					}
				}
				var res export.Result
				if err := call(ctx, e, http.MethodPost, path, api.NodesExport{Format: e.Str("format"), Names: e.Strs("name")}, &res); err != nil {
					return nil, err
				}
				if out := e.Str("output"); out != "" && dry(e) {
					// Say what would be written, write nothing.
					return exportWritten{Result: res, Output: out, DryRun: true}, nil
				}
				if out := e.Str("output"); out != "" {
					mode := os.FileMode(0o644)
					if res.Secrets {
						mode = 0o600
					}
					if err := writeFileMode(out, []byte(res.Content), mode); err != nil {
						return nil, &api.Error{Code: api.CodeBadRequest, Message: err.Error()}
					}
					return exportWritten{Result: res, Output: out}, nil
				}
				return res, nil
			},
			Human: func(w io.Writer, v any) {
				var r export.Result
				out := ""
				switch x := v.(type) {
				case exportWritten:
					r, out = x.Result, x.Output
				case export.Result:
					r = x
				}
				if out == "" {
					fmt.Fprint(w, r.Content)
					if !strings.HasSuffix(r.Content, "\n") {
						fmt.Fprintln(w)
					}
				} else {
					fmt.Fprintf(w, "wrote %d nodes to %s\n", len(r.Nodes), out)
				}
				if !r.Secrets {
					fmt.Fprintln(w, "note: secrets are placeholders (YOUR_PASSWORD, ...); add --secrets to include them")
				}
				for _, sk := range r.Skipped {
					fmt.Fprintf(w, "skipped %s: %s\n", sk.Name, sk.Reason)
				}
				for _, fs := range r.FromSubscription {
					fmt.Fprintf(w, "note: %s is %s\n", fs.Name, export.SubscriptionNote(fs.Subscription))
				}
				for _, x := range r.Warnings {
					fmt.Fprintln(w, "note: "+x)
				}
			},
		},
		{
			Noun: "node", Verb: "import", DryRun: true,
			Summary: "add nodes from share links (vless/vmess/ss/trojan/hy2/tuic), base64 lists or Clash YAML",
			Flags: []FlagSpec{
				{Name: "text", Kind: KindString, Usage: "links or YAML inline"},
				{Name: "file", Kind: KindString, Usage: "file to read, - for stdin"},
			},
			Example: `linker node import --text "vless://...#US"`,
			Run: func(ctx context.Context, e *Env) (any, error) {
				text, err := readInput(e, "file", "text")
				if err != nil {
					return nil, err
				}
				return do[api.ImportResult](ctx, e, http.MethodPost, "/v1/nodes/import", api.ImportRequest{Text: text, DryRun: dry(e)})
			},
			Human: func(w io.Writer, v any) {
				r := v.(api.ImportResult)
				humanChange(w, r.Change)
				for _, n := range r.Filled {
					fmt.Fprintf(w, "filled in %s: it has its credentials again\n", n)
				}
				for _, s := range r.Skipped {
					fmt.Fprintf(w, "skipped %s: %s\n", s.Item, s.Reason)
				}
			},
		},
		{
			Noun: "node", Verb: "remove", Summary: "remove profile nodes (and their group and rule references)", DryRun: true,
			Flags: []FlagSpec{{Name: "name", Kind: KindStrings, Required: true, Usage: "node name"}},
			Run: func(ctx context.Context, e *Env) (any, error) {
				return do[api.Change](ctx, e, http.MethodPost, "/v1/nodes/remove", api.NamesRequest{Names: e.Strs("name"), DryRun: dry(e)})
			},
			Human: humanChange,
		},
		{
			Noun: "node", Verb: "delays", Summary: "the last latency measured for each node or group (node test, the window or the menu bar), with when; does not measure",
			Flags: []FlagSpec{
				{Name: "max-age", Kind: KindInt, Default: "600", Usage: "only measurements this many seconds old or newer; 0 for every one kept (Linker keeps the last per node across restarts)"},
			},
			Example: "linker node delays --max-age 0",
			Run: func(ctx context.Context, e *Env) (any, error) {
				return do[api.Delays](ctx, e, http.MethodGet, "/v1/delays?max_age="+strconv.Itoa(e.Int("max-age")), nil)
			},
			Human: func(w io.Writer, v any) {
				d := v.(api.Delays).Delays
				for _, n := range slices.Sorted(maps.Keys(d)) {
					x := d[n]
					ago := humanAgo(time.Since(x.At))
					if x.Error != "" {
						fmt.Fprintf(w, "%-32s %-12s %s\n", n, ago, x.Error)
					} else {
						fmt.Fprintf(w, "%-32s %-12s %d ms\n", n, ago, x.MS)
					}
				}
				if len(d) == 0 {
					fmt.Fprintln(w, "nothing measured in that time: linker node test, or --max-age 0 for older results")
				}
			},
		},
		{
			Noun: "node", Verb: "test", Summary: "measure latency through nodes or groups, fastest first",
			Flags: []FlagSpec{
				{Name: "name", Kind: KindStrings, Usage: "node or group (default: every node)"},
				{Name: "group", Kind: KindString, Usage: "test every member of this group"},
				{Name: "url", Kind: KindString, Usage: "test URL (default: profile test_url)"},
				{Name: "timeout-ms", Kind: KindInt, Default: "5000", Usage: "per-node timeout"},
			},
			Example: "linker node test --group Proxy",
			Run: func(ctx context.Context, e *Env) (any, error) {
				req := api.TestRequest{Names: e.Strs("name"), Group: e.Str("group"), URL: e.Str("url"), TimeoutMS: e.Int("timeout-ms")}
				return do[api.TestResult](ctx, e, http.MethodPost, "/v1/test", req)
			},
			Human: humanTest,
		},
	}
}

func nodeRoutingCommands() []*Command {
	return []*Command{
		{
			Noun: "node", Verb: "nickname", DryRun: true,
			Summary: "give a node a display name (empty --nickname removes it); rules keep using the node name",
			Flags: []FlagSpec{
				{Name: "name", Kind: KindString, Required: true, Usage: "node name"},
				{Name: "nickname", Kind: KindString, Usage: "name to show, at most 40 characters"},
			},
			Example: "linker node nickname --name \"台湾HiNet[M][Trojan]\" --nickname 台湾家宽",
			Run: func(ctx context.Context, e *Env) (any, error) {
				return do[api.Change](ctx, e, http.MethodPost, "/v1/nodes/nickname", api.Nickname{Name: e.Str("name"), Nickname: e.Str("nickname"), DryRun: dry(e)})
			},
			Human: humanChange,
		},
		{
			Noun: "node", Verb: "via", DryRun: true,
			Summary: "chain proxies: the node connects through another node or group (empty --via connects it directly)",
			Flags: []FlagSpec{
				{Name: "name", Kind: KindString, Required: true, Usage: "node name"},
				{Name: "via", Kind: KindString, Usage: "node or group to connect through; empty removes the chain"},
			},
			Example: "linker node via --name \"US Home\" --via HK",
			Run: func(ctx context.Context, e *Env) (any, error) {
				return do[api.Change](ctx, e, http.MethodPost, "/v1/nodes/via", api.Via{Name: e.Str("name"), Via: e.Str("via"), DryRun: dry(e)})
			},
			Human: humanChange,
		},
		{
			Noun: "node", Verb: "speed",
			Summary: "measure download speed through the quickest nodes and move speed-picked groups (Auto, Auto <CC>) to the fastest; about 1 MB per node (--dry-run measures and says where they would go)", DryRun: true,
			Flags: []FlagSpec{{Name: "last", Kind: KindBool, Usage: "show the last results without measuring"}},
			Run: func(ctx context.Context, e *Env) (any, error) {
				if e.Bool("last") {
					return get[api.SpeedPick]("/v1/speed")(ctx, e)
				}
				return do[api.SpeedPick](ctx, e, http.MethodPost, "/v1/speed", api.SpeedRequest{DryRun: dry(e)})
			},
		},
		{
			Noun: "node", Verb: "regions", Summary: "where each node's traffic exits, as measured earlier (node locate); reads the cache, measures nothing",
			Flags:   []FlagSpec{{Name: "name", Kind: KindStrings, Usage: "only these nodes (repeatable)"}},
			Example: `linker node regions --name "JP 01"`,
			Run: func(ctx context.Context, e *Env) (any, error) {
				var all map[string]api.Region
				if err := call(ctx, e, http.MethodGet, "/v1/regions", nil, &all); err != nil || len(e.Strs("name")) == 0 {
					return all, err
				}
				out := map[string]api.Region{}
				for _, n := range e.Strs("name") {
					if r, ok := all[n]; ok {
						out[n] = r
					}
				}
				return out, nil
			},
		},
		{
			Noun: "node", Verb: "locate", Summary: "measure where each node's traffic exits (country and city of its real exit IP), through the node; cached 24 h",
			Flags: []FlagSpec{
				{Name: "name", Kind: KindStrings, Usage: "node name (default: every node)"},
				{Name: "force", Kind: KindBool, Usage: "measure again even if a recent result exists"},
			},
			Run: func(ctx context.Context, e *Env) (any, error) {
				return do[map[string]api.Region](ctx, e, http.MethodPost, "/v1/regions/locate", api.LocateRequest{Names: e.Strs("name"), Force: e.Bool("force")})
			},
		},
		{
			Noun: "node", Verb: "unlock", DryRun: true,
			Summary: "check whether services (Netflix, Disney+, YouTube Premium, ChatGPT, Claude, Gemini) work through lines, and in which region: asks those services through each line, spaced out; results are reused for 6 h. Needs Linker on; at most 100 lines and 10 minutes per check. The check goes on if this command is stopped (`linker unlock cancel` stops it); --dry-run says what would be asked and what comes from the cache, asking nothing",
			Flags: []FlagSpec{
				{Name: "node", Kind: KindStrings, Usage: "line to check (repeatable; default: every line)"},
				{Name: "group", Kind: KindString, Usage: "check this group's lines instead"},
				{Name: "target", Kind: KindStrings, Usage: "service id from `linker unlock list`, e.g. netflix (repeatable; default: every service)"},
				{Name: "force", Kind: KindBool, Usage: "ask again results younger than 6 h (not those of the last 10 minutes)"},
			},
			Example: `linker node unlock --node "JP 01" --target netflix`,
			Run: func(ctx context.Context, e *Env) (any, error) {
				req := api.UnlockCheckRequest{Nodes: e.Strs("node"), Group: e.Str("group"), Targets: e.Strs("target"), Force: e.Bool("force"), DryRun: dry(e)}
				return do[api.UnlockCheck](ctx, e, http.MethodPost, "/v1/unlock/check", req)
			},
			Human: humanUnlockCheck,
		},
	}
}
