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

func settingsCommands() []*Command {
	return []*Command{
		{
			Noun: "settings", Verb: "show", Summary: "everyday settings: local proxy port, LAN access, test URL, DNS, launch at login, the app's accent colour",
			Run: get[api.Settings]("/v1/settings"),
		},
		{
			Noun: "settings", Verb: "set", Summary: "change everyday settings (unset flags keep their value)", DryRun: true,
			Flags: []FlagSpec{
				{Name: "core", Kind: KindString, Usage: "proxy core: sing-box, mihomo, xray or concord", Enum: profile.CoreNames},
				{Name: "listen", Kind: KindString, Usage: "local HTTP+SOCKS proxy, e.g. 127.0.0.1:7890"},
				{Name: "browser-listen", Kind: KindString, Usage: "the browser extension's local address, e.g. 127.0.0.1:7891 (empty: none)"},
				{Name: "socks-listen", Kind: KindString, Usage: "an extra SOCKS5-only port, e.g. 127.0.0.1:7892 ('' turns it off; open to the LAN with --allow-lan, without a password)"},
				{Name: "http-listen", Kind: KindString, Usage: "an extra HTTP-only port, e.g. 127.0.0.1:7893 ('' turns it off; open to the LAN with --allow-lan, without a password)"},
				{Name: "ipv6", Kind: KindOnOff, Usage: "IPv6 (off: names resolve to IPv4 only and connections to public IPv6 are refused, never sent around the proxy; desktop only)"},
				{Name: "tun-stack", Kind: KindString, Usage: "enhanced mode's network stack", Enum: []string{"system", "gvisor", "mixed"}},
				{Name: "tun-mtu", Kind: KindInt, Usage: "enhanced mode's interface MTU, 1280 to 9000 (0: the core's default)"},
				{Name: "fake-ip-filter", Kind: KindStrings, Usage: "a name that keeps its real answer while Fake IP is on: example.com, +.example.com (with subdomains), .example.com (subdomains only), *.example.com, geosite:<category>, rule-set:<name> (repeatable; replaces the list; '' clears it)"},
				{Name: "tun-strict-route", Kind: KindOnOff, Usage: "enhanced mode keeps traffic from going around the interface (off only to debug: DNS may leak)"},
				{Name: "quick-links-trusted", Kind: KindStrings, Usage: "the kinds of linker:// link that still run without asking: a subset of the trusted ones, or none (trust itself is given in the app, when a link asks)", Enum: []string{"mode", "select", "route", "none"}},
				{Name: "allow-lan", Kind: KindOnOff, Usage: "let other devices use the proxy"},
				{Name: "test-url", Kind: KindString, Usage: "latency test URL"},
				{Name: "dns-remote", Kind: KindStrings, Usage: "resolver for proxied traffic (repeatable)"},
				{Name: "dns-direct", Kind: KindStrings, Usage: "resolver for direct traffic (repeatable; system = OS resolver)"},
				{Name: "tailscale-bypass", Kind: KindOnOff, Usage: "opt-in tailnet/process bypass in enhanced mode"},
				{Name: "log-level", Kind: KindString, Usage: "the least important log lines kept (trace, debug, info, warn, error); takes effect at once, connections stay up", Enum: []string{"trace", "debug", "info", "warn", "error"}},
				{Name: "launch-at-login", Kind: KindOnOff, Usage: "start Linker when you log in (only when the Linker app runs)"},
				{Name: "menu-bar-speed", Kind: KindOnOff, Usage: "speed next to the menu-bar icon (only when the Linker app runs)"},
				{Name: "launch-silently", Kind: KindOnOff, Usage: "opened at login, start in the tray (menu bar) without the window (only when the Linker app runs)"},
				{Name: "lightweight-window", Kind: KindOnOff, Usage: "closing the window frees it, leaving the tray and the core; opening it builds it again (only when the Linker app runs)"},
				{Name: "update-reminders", Kind: KindOnOff, Usage: "look for new Linker releases by itself and say when one is out (on by default); off, `linker update check --force` and the app's Check button still look"},
				{Name: "android-per-app", Kind: KindString, Usage: "Linker for Android: off, include (only --android-app apps use the VPN) or exclude (they go around it)", Enum: []string{"off", "include", "exclude"}},
				{Name: "android-app", Kind: KindStrings, Usage: "an Android package for the per-app VPN (repeatable; replaces the list)"},
				{Name: "accent", Kind: KindString, Usage: "the accent colour of the app and the LAN web UI on this computer (default mist)", Enum: api.Accents},
				{Name: "privacy-mode", Kind: KindOnOff, Usage: "mask IPs, domains, node/subscription names and links in the app UI and redact MCP results (screenshot mode)"},
			},
			Example:  "linker settings set --listen 127.0.0.1:7899",
			Examples: []string{"linker settings set --socks-listen 127.0.0.1:7892 --dry-run", "linker settings set --http-listen ''"},
			Run: func(ctx context.Context, e *Env) (any, error) {
				// PATCH: only what is given changes, even if something else
				// changes the settings at the same time.
				req := api.SettingsPatch{DryRun: dry(e)}
				if e.Has("core") {
					v := e.Str("core")
					req.Core = &v
				}
				if e.Has("listen") {
					v := e.Str("listen")
					req.Listen = &v
				}
				if e.Has("test-url") {
					v := e.Str("test-url")
					req.TestURL = &v
				}
				if e.Has("browser-listen") {
					v := e.Str("browser-listen")
					req.BrowserListen = &v
				}
				if e.Has("socks-listen") {
					v := e.Str("socks-listen")
					req.SOCKSListen = &v
				}
				if e.Has("http-listen") {
					v := e.Str("http-listen")
					req.HTTPListen = &v
				}
				if e.Has("tun-stack") {
					v := e.Str("tun-stack")
					req.TUNStack = &v
				}
				if e.Has("tun-mtu") {
					v := e.Int("tun-mtu")
					req.TUNMTU = &v
				}
				if e.Has("fake-ip-filter") {
					list := []string{}
					for _, v := range e.Strs("fake-ip-filter") {
						if v = strings.TrimSpace(v); v != "" {
							list = append(list, v)
						}
					}
					req.FakeIPFilter = &list
				}
				if e.Has("log-level") {
					v := e.Str("log-level")
					req.LogLevel = &v
				}
				if e.Has("accent") {
					v := e.Str("accent")
					req.Accent = &v
				}
				if v := e.Strs("quick-links-trusted"); len(v) > 0 {
					kinds := []string{}
					for _, k := range v {
						for _, k := range strings.Split(k, ",") {
							if k = strings.TrimSpace(k); k != "" && k != "none" {
								kinds = append(kinds, k)
							}
						}
					}
					req.QuickLinksTrusted = &kinds
				}
				if v := e.Strs("dns-remote"); len(v) > 0 {
					req.DNSRemote = &v
				}
				if v := e.Strs("dns-direct"); len(v) > 0 {
					req.DNSDirect = &v
				}
				if e.Has("android-per-app") || len(e.Strs("android-app")) > 0 {
					// The section is replaced as a whole: keep what is not given.
					cur, err := get[api.Settings]("/v1/settings")(ctx, e)
					if err != nil {
						return nil, err
					}
					a := profile.Android{}
					if c := cur.(api.Settings).Android; c != nil {
						a = *c
					}
					if e.Has("android-per-app") {
						a.PerApp = e.Str("android-per-app")
					}
					if v := e.Strs("android-app"); len(v) > 0 {
						a.Apps = v
					}
					req.Android = &a
				}
				for flag, dst := range map[string]**bool{"launch-at-login": &req.LaunchAtLogin, "tailscale-bypass": &req.TUNPreserveTailscale, "allow-lan": &req.AllowLAN, "ipv6": &req.IPv6, "tun-strict-route": &req.TUNStrictRoute, "menu-bar-speed": &req.MenuBarSpeed, "launch-silently": &req.LaunchSilently, "lightweight-window": &req.LightweightWindow, "update-reminders": &req.UpdateReminders, "privacy-mode": &req.PrivacyMode} {
					if v := e.Str(flag); v != "" {
						b := v == "true"
						if !b && v != "false" {
							return nil, &api.Error{Code: api.CodeBadRequest, Message: "--" + flag + " must be true or false"}
						}
						*dst = &b
					}
				}
				return do[api.Change](ctx, e, http.MethodPatch, "/v1/settings", req)
			},
			Human: humanChange,
		},
		{
			Noun: "event", Verb: "list",
			Summary: "recent routing decisions with their reasons: speed picks, line switches, app routes, reloads, moved connections",
			Flags:   []FlagSpec{{Name: "limit", Kind: KindInt, Default: "50", Usage: "how many of the latest"}},
			Run: func(ctx context.Context, e *Env) (any, error) {
				return get[api.EventList](fmt.Sprintf("/v1/events?limit=%d", e.Int("limit")))(ctx, e)
			},
			Human: func(w io.Writer, v any) {
				for _, ev := range v.(api.EventList).Events {
					fmt.Fprintf(w, "%s  %-7s %s\n", ev.Time.Local().Format("15:04:05"), ev.Kind, ev.Text)
				}
			},
		},
		{
			Noun: "log", Verb: "list",
			Summary: "the latest log lines from the proxy core and Linker, oldest first; secrets are masked",
			Flags: append(append([]FlagSpec{}, logFlags...),
				FlagSpec{Name: "limit", Kind: KindInt, Default: "200", Usage: "how many of the latest (at most 2000)"}),
			Examples: []string{"linker log list --level warn", "linker log list --source core --q tokyo --limit 50"},
			Run:      listLogs,
			Human:    humanLogs,
		},
		{
			Noun: "log", Verb: "tail",
			Summary: "print the latest log lines, then new ones as they come, until Ctrl-C (JSON: one object per line)",
			Flags: append(append([]FlagSpec{}, logFlags...),
				FlagSpec{Name: "lines", Kind: KindInt, Default: "20", Usage: "how many of the latest to print first"}),
			Examples: []string{"linker log tail --level error", "linker log tail --source linker --lines 0"},
			Run:      tailLogs,
		},
		{
			Noun: "diag", Verb: "export", DryRun: true,
			Summary: "save a report for support: version, system, settings and profile summary (names and counts), recent logs, events and errors; secrets are left out",
			Flags: []FlagSpec{
				{Name: "output", Kind: KindString, Usage: "file to write: .zip (diagnostics.json and logs.txt) or .json, mode 0600 (Windows: the folder's permissions); an existing file is replaced; - prints the JSON (default: linker-diagnostics-<time>.zip here)"},
				{Name: "profile", Kind: KindInt, Usage: "also record where Linker spends its time for this many seconds (1 to 60), and where its memory goes, for high CPU or memory use or a hang: adds goroutines.txt, cpu.pprof and heap.pprof (code locations only) to the .zip"},
			},
			Examples: []string{"linker diag export", "linker diag export --output report.json", "linker diag export --output -", "linker diag export --profile 15"},
			Run:      exportDiagnostics,
			Human:    humanDiag,
		},
		{
			Noun: "temp", Verb: "list", Summary: "temporary rules in force (made with --for, --ttl or --until), the soonest to end first",
			Run:   get[api.TempRules]("/v1/temporary"),
			Human: humanTemp,
		},
		{
			Noun: "temp", Verb: "extend", Summary: "change when a temporary rule ends", DryRun: true,
			Flags: []FlagSpec{
				{Name: "id", Kind: KindString, Required: true, Usage: "from `linker temp list`"},
				{Name: "for", Kind: KindString, Usage: "from now: 30m, 2h, 1d"},
				{Name: "until", Kind: KindString, Usage: "or until this time (RFC 3339)"},
			},
			Example: "linker temp extend --id 3f2a9c01 --for 1h",
			Run: func(ctx context.Context, e *Env) (any, error) {
				return do[api.Change](ctx, e, http.MethodPost, "/v1/temporary/extend", api.TempChange{ID: e.Str("id"), DryRun: dry(e), Temporary: api.Temporary{For: e.Str("for"), Until: e.Str("until")}})
			},
			Human: humanChange,
		},
		{
			Noun: "temp", Verb: "remove", Summary: "end a temporary rule now", DryRun: true,
			Flags: []FlagSpec{{Name: "id", Kind: KindString, Required: true, Usage: "from `linker temp list`"}},
			Run: func(ctx context.Context, e *Env) (any, error) {
				return do[api.Change](ctx, e, http.MethodPost, "/v1/temporary/remove", api.TempChange{ID: e.Str("id"), DryRun: dry(e)})
			},
			Human: humanChange,
		},
		{
			Noun: "module", Verb: "list", Summary: "modules: rule sets switched on and off as a whole, in the order they apply (addresses masked unless --secrets)",
			Flags: []FlagSpec{{Name: "secrets", Kind: KindBool, Usage: "show the full addresses (they may carry a token)"}},
			Run: func(ctx context.Context, e *Env) (any, error) {
				path := "/v1/modules"
				if e.Bool("secrets") {
					path += "?secrets=true"
				}
				return get[api.ModuleList](path)(ctx, e)
			},
			Human: humanModules,
		},
		{
			Noun: "module", Verb: "add",
			Summary: "read a module (a Surge .sgmodule or Linker's YAML) and show what it would do; it is added only with --yes or `linker module apply`",
			DryRun:  true,
			Flags: []FlagSpec{
				{Name: "url", Kind: KindString, Usage: "https address; checked for newer versions on --interval; - reads it from stdin"},
				urlFlags[0],
				{Name: "file", Kind: KindString, Usage: "a module file (- for stdin)"},
				{Name: "name", Kind: KindString, Usage: "name it (default: the module's own)"},
				{Name: "via", Kind: KindString, Usage: "where rules with a policy Linker lacks go: proxy (default, the home page choice), auto, a country code, node:<name>, direct"},
				{Name: "interval", Kind: KindString, Usage: "how often an address is checked (default 24h; at least 1h)"},
				{Name: "yes", Kind: KindBool, Usage: "add it right after showing the preview"},
			},
			Example: "linker module add --file block-ads.sgmodule",
			Run: func(ctx context.Context, e *Env) (any, error) {
				u, err := urlInput(e, false)
				if err != nil {
					return nil, err
				}
				if u != "" && e.Str("file") != "" {
					return nil, &api.Error{Code: api.CodeBadRequest, Message: "both an address and --file given", Suggestion: "pass --url (or --url-file) or --file"}
				}
				src := api.ModuleSource{URL: u, Name: e.Str("name"), Via: e.Str("via"), Interval: e.Str("interval")}
				if src.URL == "" {
					text, err := readInput(e, "file", "")
					if err != nil {
						return nil, err
					}
					src.Text = text
				}
				var pv api.ModulePreview
				err = call(ctx, e, http.MethodPost, "/v1/modules/preview", src, &pv)
				if err != nil || !e.Bool("yes") {
					return pv, err
				}
				var ch api.Change
				err = call(ctx, e, http.MethodPost, "/v1/modules/apply", api.ModuleApply{PreviewID: pv.PreviewID, DryRun: dry(e)}, &ch)
				return moduleResult{Preview: pv, Change: &ch}, err
			},
			Human: humanModuleResult,
		},
		{
			Noun: "module", Verb: "apply", Summary: "add or update a module as previewed (`linker module add` or `linker module update` print the preview id)", DryRun: true,
			Flags: []FlagSpec{{Name: "preview", Kind: KindString, Required: true, Usage: "the preview id"}},
			Run: func(ctx context.Context, e *Env) (any, error) {
				return do[api.Change](ctx, e, http.MethodPost, "/v1/modules/apply", api.ModuleApply{PreviewID: e.Str("preview"), DryRun: dry(e)})
			},
			Human: humanChange,
		},
		{
			Noun: "module", Verb: "update",
			Summary: "read a module's address now and show what a newer version changes; it is used only with --yes or `linker module apply`",
			DryRun:  true,
			Flags: []FlagSpec{
				{Name: "name", Kind: KindString, Required: true, Usage: "from `linker module list`"},
				{Name: "yes", Kind: KindBool, Usage: "apply the newer version right after showing what changes"},
			},
			Run: func(ctx context.Context, e *Env) (any, error) {
				var pv api.ModulePreview
				err := call(ctx, e, http.MethodPost, "/v1/modules/update", api.ModuleRef{Name: e.Str("name"), DryRun: dry(e) && !e.Bool("yes")}, &pv)
				if err != nil || !e.Bool("yes") || pv.PreviewID == "" {
					return pv, err
				}
				var ch api.Change
				err = call(ctx, e, http.MethodPost, "/v1/modules/apply", api.ModuleApply{PreviewID: pv.PreviewID, DryRun: dry(e)}, &ch)
				return moduleResult{Preview: pv, Change: &ch}, err
			},
			Human: humanModuleResult,
		},
		{
			Noun: "module", Verb: "enable", Summary: "turn a module on", DryRun: true,
			Flags: []FlagSpec{{Name: "name", Kind: KindString, Required: true, Usage: "from `linker module list`"}},
			Run: func(ctx context.Context, e *Env) (any, error) {
				return do[api.Change](ctx, e, http.MethodPost, "/v1/modules/enable", api.ModuleRef{Name: e.Str("name"), DryRun: dry(e)})
			},
			Human: humanChange,
		},
		{
			Noun: "module", Verb: "disable", Summary: "turn a module off; its rules stop applying", DryRun: true,
			Flags: []FlagSpec{{Name: "name", Kind: KindString, Required: true, Usage: "from `linker module list`"}},
			Run: func(ctx context.Context, e *Env) (any, error) {
				return do[api.Change](ctx, e, http.MethodPost, "/v1/modules/disable", api.ModuleRef{Name: e.Str("name"), DryRun: dry(e)})
			},
			Human: humanChange,
		},
		{
			Noun: "module", Verb: "set", Summary: "change where a module's unknown policies go, how often it is checked, or its place in the list", DryRun: true,
			Flags: []FlagSpec{
				{Name: "name", Kind: KindString, Required: true, Usage: "from `linker module list`"},
				{Name: "via", Kind: KindString, Usage: "proxy, auto, a country code, node:<name>, direct"},
				{Name: "interval", Kind: KindString, Usage: "how often its address is checked (12h, 1d)"},
				{Name: "position", Kind: KindInt, Default: "-1", Usage: "its place, 0 = first (applies first)"},
			},
			Run: func(ctx context.Context, e *Env) (any, error) {
				req := api.ModuleSet{Name: e.Str("name"), Via: e.Str("via"), Interval: e.Str("interval"), DryRun: dry(e)}
				if p := e.Int("position"); p >= 0 {
					req.Position = &p
				}
				return do[api.Change](ctx, e, http.MethodPost, "/v1/modules/set", req)
			},
			Human: humanChange,
		},
		{
			Noun: "module", Verb: "remove", Summary: "remove a module and its rules", DryRun: true,
			Flags: []FlagSpec{{Name: "name", Kind: KindString, Required: true, Usage: "from `linker module list`"}},
			Run: func(ctx context.Context, e *Env) (any, error) {
				return do[api.Change](ctx, e, http.MethodPost, "/v1/modules/remove", api.ModuleRef{Name: e.Str("name"), DryRun: dry(e)})
			},
			Human: humanChange,
		},
		{
			Noun: "notification", Verb: "list",
			Summary: "recent notifications (plans expiring, enhanced mode failing, updates, line failovers, network policies) and which kinds are on",
			Flags:   []FlagSpec{{Name: "since", Kind: KindInt, Default: "0", Usage: "only those after this id"}},
			Run: func(ctx context.Context, e *Env) (any, error) {
				return get[api.Notifications](fmt.Sprintf("/v1/notifications?since=%d", e.Int("since")))(ctx, e)
			},
			Human: humanNotifications,
		},
		{
			Noun: "autobackup", Verb: "show", Summary: "the backup schedule: on or off, how often, how many are kept, and what it last did",
			Run: get[api.AutoBackup]("/v1/backups/schedule"), Human: humanAutoBackup,
		},
		{
			Noun: "autobackup", Verb: "set", DryRun: true,
			Summary: "schedule backups of the configuration on this computer (unset flags keep their value)",
			Flags: []FlagSpec{
				{Name: "enabled", Kind: KindOnOff, Usage: "make scheduled backups"},
				{Name: "interval", Kind: KindString, Usage: "how often", Enum: api.AutoBackupIntervals},
				{Name: "keep", Kind: KindInt, Usage: "how many scheduled backups to keep, 1 to 100 (older ones are removed)"},
				{Name: "only-changed", Kind: KindOnOff, Usage: "skip a backup when the configuration is as at the last one"},
			},
			Example:  "linker autobackup set --enabled --interval 24h --keep 7",
			Examples: []string{"linker autobackup set --no-enabled", "linker autobackup set --keep 30 --no-only-changed"},
			Run: func(ctx context.Context, e *Env) (any, error) {
				req := api.AutoBackupPatch{DryRun: dry(e)}
				onOff := func(name string, dst **bool) error {
					switch v := e.Str(name); v {
					case "":
					case "true", "false":
						b := v == "true"
						*dst = &b
					default:
						return &api.Error{Code: api.CodeBadRequest, Message: "--" + name + " must be true or false"}
					}
					return nil
				}
				if err := onOff("enabled", &req.Enabled); err != nil {
					return nil, err
				}
				if err := onOff("only-changed", &req.OnlyWhenChanged); err != nil {
					return nil, err
				}
				if e.Has("interval") {
					v := e.Str("interval")
					req.Interval = &v
				}
				if e.Has("keep") {
					v := e.Int("keep")
					req.Keep = &v
				}
				if req.Enabled == nil && req.OnlyWhenChanged == nil && req.Interval == nil && req.Keep == nil {
					return nil, &api.Error{Code: api.CodeBadRequest, Message: "say what to change", Suggestion: "e.g. --enabled --interval 24h; `linker autobackup show` shows the schedule"}
				}
				return do[api.AutoBackup](ctx, e, http.MethodPatch, "/v1/backups/schedule", req)
			},
			Human: humanAutoBackup,
		},
		{
			Noun: "autobackup", Verb: "run", DryRun: true,
			Summary: "save a scheduled backup now, changed or not (restore it like a recovery point: `linker profile list-backups`)",
			Run: func(ctx context.Context, e *Env) (any, error) {
				return do[api.AutoBackupResult](ctx, e, http.MethodPost, "/v1/backups/run", api.AutoBackupRun{DryRun: dry(e)})
			},
			Human: func(w io.Writer, v any) {
				r := v.(api.AutoBackupResult)
				switch {
				case r.DryRun:
					fmt.Fprintln(w, "would save a scheduled backup now")
				case r.Backup != nil:
					fmt.Fprintf(w, "saved %s (%d bytes)\n", r.Backup.ID, r.Backup.Size)
				}
			},
		},
		{
			Noun: "notification", Verb: "set", Summary: "turn kinds of notifications on or off (unset flags keep their value)", DryRun: true,
			Flags: []FlagSpec{
				{Name: "subscription", Kind: KindOnOff, Usage: "a plan expiring, expired or running out of data"},
				{Name: "enhanced", Kind: KindOnOff, Usage: "enhanced mode failed, or the Linker Helper stopped"},
				{Name: "update", Kind: KindOnOff, Usage: "a newer Linker is out"},
				{Name: "failover", Kind: KindOnOff, Usage: "an automatic group left a line that stopped answering"},
				{Name: "network", Kind: KindOnOff, Usage: "a network policy took effect"},
				{Name: "temporary", Kind: KindOnOff, Usage: "a temporary rule ended"},
				{Name: "modules", Kind: KindOnOff, Usage: "a module has a newer version to look at"},
				{Name: "smart", Kind: KindOnOff, Usage: "a smart group moved to a member that scores better"},
				{Name: "backup", Kind: KindOnOff, Usage: "scheduled backups keep failing (said once, until one works)"},
			},
			Example: "linker notification set --failover --no-temporary",
			Run: func(ctx context.Context, e *Env) (any, error) {
				req := api.NotificationSettings{Settings: map[string]bool{}, DryRun: dry(e)}
				for _, c := range api.NoteCategories {
					if v := e.Str(c); v != "" {
						if v != "true" && v != "false" {
							return nil, &api.Error{Code: api.CodeBadRequest, Message: "--" + c + " must be true or false"}
						}
						req.Settings[c] = v == "true"
					}
				}
				if len(req.Settings) == 0 {
					return nil, &api.Error{Code: api.CodeBadRequest, Message: "say which kinds to change", Suggestion: "e.g. --failover true; `linker notification list` shows them"}
				}
				return do[api.Notifications](ctx, e, http.MethodPatch, "/v1/notifications", req)
			},
			Human: humanNotifications,
		},
	}
}
