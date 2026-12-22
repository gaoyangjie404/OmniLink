package cli

import (
	"context"
	"fmt"
	"github.com/chenhg5/linker/internal/api"
	"github.com/chenhg5/linker/internal/profile"
	"io"
	"net/http"
	"strings"
)

func subscriptionCommands() []*Command {
	return []*Command{
		{
			Noun: "sub", Verb: "list", Summary: "list subscriptions: the one in use marked *, nodes, data used and left, expiry, last update and errors (URLs masked)", Aliases: []string{"subscription list"},
			Run: get[[]api.SubscriptionInfo]("/v1/subscriptions"),
			Human: func(w io.Writer, v any) {
				for _, s := range v.([]api.SubscriptionInfo) {
					mark := "  "
					if s.Active {
						mark = "* "
					}
					line := fmt.Sprintf("%s%-16s %4d nodes", mark, s.Name, s.Nodes)
					if s.Kind == profile.SubscriptionFile {
						line += " · local file"
						if s.FileName != "" {
							line += " (" + s.FileName + ")"
						}
					}
					if u := s.Usage; u != nil {
						if u.Total > 0 {
							line += fmt.Sprintf(" · %s of %s used", bytes(u.Used), bytes(u.Total))
						}
						if u.DaysLeft != nil {
							line += fmt.Sprintf(" · expires %s (%d days)", u.Expire[:10], *u.DaysLeft)
						}
						if u.Alert != "" {
							line += " · " + strings.ToUpper(u.Alert)
						}
					}
					if s.Kind == profile.SubscriptionFile {
						// A local file never updates by itself.
					} else if s.Interval == "" {
						line += " · manual"
					} else {
						line += " · every " + strings.TrimSuffix(strings.TrimSuffix(s.Interval, "0s"), "0m")
					}
					if s.LastError != "" {
						line += fmt.Sprintf(" · failing (%d in a row): %s", s.Failures, s.LastError)
					}
					fmt.Fprintln(w, line)
				}
			},
		},
		{
			Noun: "sub", Verb: "set", DryRun: true, Aliases: []string{"subscription set"},
			Summary: "change a subscription: update interval, filter/exclude regexes, renames and flags; nodes renamed keep their place in groups, rules and selections",
			Flags:   subEditFlags(),
			Example: `linker sub set --name airport --exclude "剩余|到期" --rename "^【.*?】=>" --flag`,
			Run: func(ctx context.Context, e *Env) (any, error) {
				req, err := subEdit(e)
				if err != nil {
					return nil, err
				}
				req.DryRun = dry(e)
				return do[api.Change](ctx, e, http.MethodPost, "/v1/subscriptions/set", req)
			},
			Human: humanChange,
		},
		{
			Noun: "sub", Verb: "preview", Aliases: []string{"subscription preview"},
			Summary: "show how a change to filter, exclude, renames or flags would name and filter the cached nodes, without saving",
			Flags:   subEditFlags(),
			Example: `linker sub preview --name airport --filter "港|日本"`,
			Run: func(ctx context.Context, e *Env) (any, error) {
				req, err := subEdit(e)
				if err != nil {
					return nil, err
				}
				return do[api.SubscriptionPreview](ctx, e, http.MethodPost, "/v1/subscriptions/preview", req)
			},
			Human: func(w io.Writer, v any) {
				p := v.(api.SubscriptionPreview)
				for _, n := range p.Nodes {
					mark := "+"
					if !n.Kept {
						mark = "-"
					}
					if n.Name != n.Original {
						fmt.Fprintf(w, "%s %s  ←  %s\n", mark, n.Name, n.Original)
					} else {
						fmt.Fprintf(w, "%s %s\n", mark, n.Name)
					}
				}
				fmt.Fprintf(w, "%d of %d kept, %d renamed\n", p.Kept, p.Total, p.Renamed)
				for _, f := range p.Follow {
					fmt.Fprintf(w, "follows the rename: %s → %s (%s)\n", f.Name, f.NewName, strings.Join(f.Where, "; "))
				}
				for _, l := range p.Lost {
					fmt.Fprintf(w, "dropped but used: %s (%s)\n", l.Name, strings.Join(l.Where, "; "))
				}
			},
		},
		{
			Noun: "sub", Verb: "add", Summary: "add a subscription (fetched right away unless --no-update)", DryRun: true,
			Aliases: []string{"subscription add"},
			Flags: []FlagSpec{
				{Name: "name", Kind: KindString, Required: true, Usage: "subscription name"},
				{Name: "url", Kind: KindString, Usage: "subscription URL (base64 links or Clash YAML); - reads it from stdin; required unless --url-file"},
				urlFlags[0],
				{Name: "filter", Kind: KindString, Usage: "keep nodes whose name matches this regex"},
				{Name: "interval", Kind: KindString, Usage: "auto-update interval, e.g. 12h (default: the provider's suggestion, else 24h; 0 for manual)"},
				{Name: "group", Kind: KindString, Usage: "add its nodes to this group (created as select)"},
				{Name: "no-update", Kind: KindBool, Usage: "do not fetch now"},
			},
			Example: `printf '%s\n' "$SUB_URL" | linker sub add --name airport --url - --group Proxy`,
			Run: func(ctx context.Context, e *Env) (any, error) {
				u, err := urlInput(e, true)
				if err != nil {
					return nil, err
				}
				req := api.SubscriptionAdd{
					Subscription: profile.Subscription{Name: e.Str("name"), URL: u, Filter: e.Str("filter"), Interval: e.Str("interval")},
					Group:        e.Str("group"), Update: !e.Bool("no-update"), DryRun: dry(e),
				}
				return do[api.Change](ctx, e, http.MethodPost, "/v1/subscriptions/add", req)
			},
			Human: humanChange,
		},
		{
			Noun: "sub", Verb: "update", Summary: "fetch subscriptions now (all when no --name)", Aliases: []string{"subscription update"},
			Flags: []FlagSpec{{Name: "name", Kind: KindStrings, Usage: "subscription name"}},
			Run: func(ctx context.Context, e *Env) (any, error) {
				return do[[]api.SubscriptionUpdateResult](ctx, e, http.MethodPost, "/v1/subscriptions/update", api.NamesRequest{Names: e.Strs("name")})
			},
		},
		{
			Noun: "sub", Verb: "use", DryRun: true, Aliases: []string{"subscription use"},
			Summary: "switch the active subscription: only its lines are used, everywhere (manual: only the lines added by hand in the main group; all: every line)",
			Flags:   []FlagSpec{{Name: "name", Kind: KindString, Required: true, Usage: "subscription name, manual or all"}},
			Example: "linker sub use --name tapnow",
			Run: func(ctx context.Context, e *Env) (any, error) {
				switch name := e.Str("name"); name {
				case "all":
					return do[api.Change](ctx, e, http.MethodPost, "/v1/lines/from", api.LinesFromRequest{Source: "", DryRun: dry(e)})
				case "manual":
					return do[api.Change](ctx, e, http.MethodPost, "/v1/lines/from", api.LinesFromRequest{Source: "profile", DryRun: dry(e)})
				default:
					return do[api.Change](ctx, e, http.MethodPost, "/v1/subscriptions/active", api.SubscriptionActiveRequest{Name: name, DryRun: dry(e)})
				}
			},
			Human: humanChange,
		},
		{
			Noun: "sub", Verb: "remove", Summary: "remove subscriptions", DryRun: true, Aliases: []string{"subscription remove"},
			Flags: []FlagSpec{{Name: "name", Kind: KindStrings, Required: true, Usage: "subscription name"}},
			Run: func(ctx context.Context, e *Env) (any, error) {
				return do[api.Change](ctx, e, http.MethodPost, "/v1/subscriptions/remove", api.NamesRequest{Names: e.Strs("name"), DryRun: dry(e)})
			},
			Human: humanChange,
		},
	}
}
