package cli

import (
	"context"
	"fmt"
	"github.com/chenhg5/linker/internal/api"
	"github.com/chenhg5/linker/internal/netinfo"
	"github.com/chenhg5/linker/internal/profile"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
)

func observationCommands() []*Command {
	return []*Command{
		{
			Noun: "unlock", Verb: "list", Summary: "the services Linker can check, the list in use, and each line's last results (checks nothing; node unlock checks)",
			Flags:   []FlagSpec{{Name: "node", Kind: KindStrings, Usage: "only these lines' results (repeatable)"}},
			Example: `linker unlock list --node "JP 01"`,
			Run: func(ctx context.Context, e *Env) (any, error) {
				var st api.UnlockState
				if err := call(ctx, e, http.MethodGet, "/v1/unlock", nil, &st); err != nil || len(e.Strs("node")) == 0 {
					return st, err
				}
				keep := map[string]map[string]api.UnlockResult{}
				for _, n := range e.Strs("node") {
					if r, ok := st.Results[n]; ok {
						keep[n] = r
					}
				}
				st.Results = keep
				return st, nil
			},
			Human: humanUnlockList,
		},
		{
			Noun: "unlock", Verb: "cancel", Summary: "stop the service check under way (node unlock); what it has not checked yet is not kept",
			Run: func(ctx context.Context, e *Env) (any, error) {
				return do[api.UnlockCancel](ctx, e, http.MethodPost, "/v1/unlock/cancel", nil)
			},
			Human: func(w io.Writer, v any) {
				if v.(api.UnlockCancel).Canceled {
					fmt.Fprintln(w, "stopped the service check")
				} else {
					fmt.Fprintln(w, "no service check was running")
				}
			},
		},
		{
			Noun: "unlock", Verb: "update", DryRun: true,
			Summary: "download a newer list of services to check (default: the address used last, else Linker's own list on GitHub; https only); a list that breaks the limits is refused and the one in use stays",
			Flags:   []FlagSpec{{Name: "url", Kind: KindString, Usage: "https address of a list in Linker's format"}},
			Example: "linker unlock update --dry-run",
			Run: func(ctx context.Context, e *Env) (any, error) {
				return do[api.UnlockUpdate](ctx, e, http.MethodPost, "/v1/unlock/update", api.UnlockUpdateRequest{URL: e.Str("url"), DryRun: dry(e)})
			},
			Human: humanUnlockUpdate,
		},
		{
			Noun: "app", Verb: "list", Summary: "apps that used the network recently, the route they took, and any per-app rule",
			Run: get[api.AppList]("/v1/apps"),
		},
		{
			Noun: "app", Verb: "route", DryRun: true,
			Summary: "choose how one app's traffic goes: follow (home page and rules), auto (fastest node), a country code (fastest node exiting there), node:<name> (that node), proxy or direct",
			Flags: []FlagSpec{
				{Name: "name", Kind: KindString, Required: true, Usage: "app name as `linker app list` shows it"},
				{Name: "via", Kind: KindString, Required: true, Usage: "follow, auto, proxy, direct, a country code such as US, or one node: node:<name>"},
				{Name: "for", Kind: KindString, Usage: "temporary: for how long (30m, 2h, 1d); undone by itself, without changing your rules"},
				{Name: "until", Kind: KindString, Usage: "temporary: until this time (RFC 3339, e.g. 2026-12-01T23:59:00+08:00)"},
			},
			Example: "linker app route --name ChatGPT --via US",
			Run: func(ctx context.Context, e *Env) (any, error) {
				return do[api.Change](ctx, e, http.MethodPost, "/v1/apps/route", api.AppRoute{Name: e.Str("name"), Via: e.Str("via"), DryRun: dry(e),
					Temporary: api.Temporary{For: e.Str("for"), Until: e.Str("until")}})
			},
			Human: humanChange,
		},
		{
			Noun: "traffic", Verb: "show", Summary: "current upload/download speed, totals and open connections",
			Run: get[api.Traffic]("/v1/traffic"),
			Human: func(w io.Writer, v any) {
				t := v.(api.Traffic)
				fmt.Fprintf(w, "↑ %s/s  ↓ %s/s  · total ↑ %s ↓ %s · %d connections\n",
					bytes(t.UpBPS), bytes(t.DownBPS), bytes(t.UpTotal), bytes(t.DownTotal), t.Connections)
			},
		},
		{
			Noun: "conn", Verb: "list", Summary: "open connections: host, app, rule and route, newest first",
			Aliases: []string{"connection list"},
			Run:     get[api.ConnectionList]("/v1/connections"),
			Human: func(w io.Writer, v any) {
				for _, c := range v.(api.ConnectionList).Connections {
					app := c.Process
					if i := strings.LastIndexAny(app, "/\\"); i >= 0 {
						app = app[i+1:]
					}
					fmt.Fprintf(w, "%-32s %-14s %-28s ↑%-8s ↓%s\n", c.Host, app, strings.Join(c.Chain, " → "), bytes(c.Upload), bytes(c.Download))
				}
			},
		},
		{
			Noun: "request", Verb: "list", Summary: "request history: open and recently closed connections (the last 1000), newest first, with app, rule, route and bytes",
			Aliases: []string{"req list"},
			Flags: []FlagSpec{
				{Name: "app", Kind: KindString, Usage: "only this app (name or path, substring)"},
				{Name: "host", Kind: KindString, Usage: "only hosts containing this"},
				{Name: "via", Kind: KindString, Usage: "direct, proxy or reject", Enum: []string{"direct", "proxy", "reject"}},
				{Name: "state", Kind: KindString, Usage: "active, closed or failed", Enum: []string{"active", "closed", "failed"}},
				{Name: "q", Kind: KindString, Usage: "search host, address, app, rule and route: every word must match, -word must not, \"a phrase\" is one word"},
				{Name: "collapse", Kind: KindBool, Usage: "fold repeats next to each other (same target, app, line and outcome) into one row with a count"},
				{Name: "limit", Kind: KindInt, Default: "50", Usage: "at most this many (up to 1000)"},
			},
			Example: "linker request list --q 'github -chrome' --collapse",
			Run: func(ctx context.Context, e *Env) (any, error) {
				q := url.Values{}
				for _, k := range []string{"app", "host", "via", "state", "q"} {
					if v := e.Str(k); v != "" {
						q.Set(k, v)
					}
				}
				if e.Bool("collapse") {
					q.Set("collapse", "true")
				}
				q.Set("limit", strconv.Itoa(e.Int("limit")))
				return do[api.RequestList](ctx, e, http.MethodGet, "/v1/requests?"+q.Encode(), nil)
			},
			Human: func(w io.Writer, v any) {
				l := v.(api.RequestList)
				for _, r := range l.Requests {
					state := "    "
					if r.Error != "" {
						state = "fail"
					} else if r.Active {
						state = "open"
					}
					host := r.Host
					if r.Count > 1 {
						host = fmt.Sprintf("%s ×%d", host, r.Count)
					}
					fmt.Fprintf(w, "%s %s %-32s %-16s %-28s ↑%-8s ↓%s\n", r.Start.Local().Format("15:04:05"), state, host, r.App, strings.Join(r.Chain, " → "), bytes(r.Upload), bytes(r.Download))
					if r.Error != "" {
						fmt.Fprintf(w, "         %s\n", r.Error)
					}
				}
				if l.Total > len(l.Requests) {
					fmt.Fprintf(w, "(%d of %d; --limit for more)\n", len(l.Requests), l.Total)
				}
			},
		},
		{
			Noun: "device", Verb: "list", Summary: "LAN proxy clients, recent requests and traffic retained for 90 days",
			Run: get[api.DeviceList]("/v1/devices"),
			Human: func(w io.Writer, v any) {
				for _, d := range v.(api.DeviceList).Devices {
					fmt.Fprintf(w, "%-39s %-20s %d open  ↑%-9s ↓%-9s %s\n", d.IP, d.Name, d.Active, bytes(d.Up), bytes(d.Down), d.Route)
				}
			},
		},
		{
			Noun: "device", Verb: "setup", Summary: "LAN interface addresses and shared HTTP/SOCKS5 proxy port",
			Run: get[api.LAN]("/v1/lan"),
			Human: func(w io.Writer, v any) {
				l := v.(api.LAN)
				fmt.Fprintf(w, "allow_lan=%t running=%t listen=%s\n", l.AllowLAN, l.Running, l.Listen)
				if l.AllowLAN {
					for _, a := range l.Addresses {
						fmt.Fprintf(w, "%s  %s\n", net.JoinHostPort(a.IP, strconv.Itoa(l.Port)), a.Interface)
					}
				}
			},
		},
		{
			Noun: "device", Verb: "route", Summary: "put an exact SRC-IP-CIDR rule first, overriding existing site and app rules", DryRun: true,
			Flags:   []FlagSpec{{Name: "ip", Kind: KindString, Required: true, Usage: "device IPv4 or IPv6 address"}, {Name: "via", Kind: KindString, Required: true, Usage: "follow, proxy, auto, direct, reject, country code or node:<name>"}},
			Example: "linker device route --ip 192.168.1.50 --via direct --dry-run",
			Run: func(ctx context.Context, e *Env) (any, error) {
				return do[api.Change](ctx, e, http.MethodPost, "/v1/devices/route", api.DeviceRoute{IP: e.Str("ip"), Via: e.Str("via"), DryRun: dry(e)})
			},
			Human: humanChange,
		},
		{
			Noun: "device", Verb: "gateway status", Summary: "gateway mode on this computer: whether LAN devices that use it as their gateway and DNS go through Linker, and which address they set",
			Run: get[api.LAN]("/v1/lan"),
			Human: func(w io.Writer, v any) {
				g := v.(api.LAN).DesktopGateway
				if g == nil {
					fmt.Fprintln(w, "gateway mode is not available here")
					return
				}
				state := "off"
				switch {
				case g.Active:
					state = "on"
				case g.Enabled:
					state = "on, not active: " + g.Reason
					if g.Detail != "" {
						state += " (" + g.Detail + ")"
					}
				}
				fmt.Fprintf(w, "gateway mode: %s\n", state)
				for _, a := range g.Addresses {
					fmt.Fprintf(w, "  devices: gateway and DNS %s, subnet mask %s (%s)\n", a.IP, a.Netmask, g.Interface)
				}
				if g.DNSError != "" {
					fmt.Fprintf(w, "  DNS on port 53 is not served (%s); devices' DNS still works through this computer\n", g.DNSError)
				}
				if g.Enabled {
					fmt.Fprintln(w, "  any device on this network that uses this computer as its gateway goes through Linker, without a password: only on a network you trust")
				}
			},
		},
		{
			Noun: "device", Verb: "gateway on", DryRun: true,
			Summary: "gateway mode: LAN devices (phones, TVs, consoles) that set this computer as their gateway and DNS go through Linker, all their TCP and UDP; needs enhanced mode; any device on the network can use it, so only on a network you trust",
			Example: "linker device gateway on --dry-run",
			Run: func(ctx context.Context, e *Env) (any, error) {
				return do[api.Change](ctx, e, http.MethodPost, "/v1/lan/gateway", api.DesktopGatewaySet{Enabled: true, DryRun: dry(e)})
			},
			Human: humanChange,
		},
		{
			Noun: "device", Verb: "gateway off", DryRun: true,
			Summary: "turn gateway mode off: IP forwarding and the LAN DNS go back as they were",
			Run: func(ctx context.Context, e *Env) (any, error) {
				return do[api.Change](ctx, e, http.MethodPost, "/v1/lan/gateway", api.DesktopGatewaySet{Enabled: false, DryRun: dry(e)})
			},
			Human: humanChange,
		},
		{
			Noun: "gateway", Verb: "on", Summary: "router mode: capture every device on the LAN interfaces (Linux router, daemon as root)", DryRun: true,
			Flags:   []FlagSpec{{Name: "interface", Kind: KindStrings, Usage: "LAN interface to capture; repeatable (default: the profile's, else br-lan)"}},
			Example: "linker gateway on --dry-run",
			Run: func(ctx context.Context, e *Env) (any, error) {
				return do[api.Change](ctx, e, http.MethodPost, "/v1/gateway", api.GatewaySet{Enabled: true, Interfaces: e.Strs("interface"), DryRun: dry(e)})
			},
			Human: humanChange,
		},
		{
			Noun: "gateway", Verb: "off", Summary: "turn router mode off: LAN devices are no longer captured", DryRun: true,
			Run: func(ctx context.Context, e *Env) (any, error) {
				return do[api.Change](ctx, e, http.MethodPost, "/v1/gateway", api.GatewaySet{Enabled: false, DryRun: dry(e)})
			},
			Human: humanChange,
		},
		{
			Noun: "stats", Verb: "series", Summary: "data used over time by app, line or device: today by hour, 7 or 30 days by day, largest first with a curve each",
			Flags: []FlagSpec{
				{Name: "by", Kind: KindString, Default: "app", Usage: "app, line or device", Enum: []string{"app", "line", "device"}},
				{Name: "range", Kind: KindString, Default: "7d", Usage: "today, 7d or 30d", Enum: []string{"today", "7d", "30d"}},
				{Name: "top", Kind: KindInt, Default: "10", Usage: "items before the rest are one \"Other\" (1 to 50)"},
			},
			Example: "linker stats series --by device --range today",
			Run: func(ctx context.Context, e *Env) (any, error) {
				q := url.Values{"by": {e.Str("by")}, "range": {e.Str("range")}, "top": {strconv.Itoa(e.Int("top"))}}
				return do[api.UsageSeries](ctx, e, http.MethodGet, "/v1/stats/series?"+q.Encode(), nil)
			},
			Human: humanUsageSeries,
		},
		{
			Noun: "stats", Verb: "show", Summary: "data used per day and month, by app and by line (kept 90 days in stats.json)",
			Aliases: []string{"usage show"},
			Flags:   []FlagSpec{{Name: "days", Kind: KindInt, Default: "7", Usage: "how many recent days (up to 90)"}},
			Example: "linker stats show --days 30",
			Run: func(ctx context.Context, e *Env) (any, error) {
				return do[api.Usage](ctx, e, http.MethodGet, "/v1/stats?days="+strconv.Itoa(e.Int("days")), nil)
			},
			Human: func(w io.Writer, v any) {
				u := v.(api.Usage)
				top := func(items []api.UsageItem) string {
					var parts []string
					for i, it := range items {
						if i == 3 {
							break
						}
						parts = append(parts, fmt.Sprintf("%s %s", it.Name, bytes(it.Up+it.Down)))
					}
					return strings.Join(parts, ", ")
				}
				for _, d := range u.Days {
					fmt.Fprintf(w, "%s  ↑ %-9s ↓ %-9s apps: %s · lines: %s\n", d.Date, bytes(d.Up), bytes(d.Down), top(d.Apps), top(d.Vias))
				}
				for _, m := range u.Months {
					fmt.Fprintf(w, "%s     ↑ %-9s ↓ %s\n", m.Date, bytes(m.Up), bytes(m.Down))
				}
				if len(u.Days) == 0 {
					fmt.Fprintln(w, "no traffic counted yet")
				}
			},
		},
		{
			Noun: "network", Verb: "show", Summary: "the network this computer is on (gateway, router MAC, Wi-Fi), the network policies and what the matching one sets",
			Run: get[api.Network]("/v1/network"),
			Human: func(w io.Writer, v any) {
				n := v.(api.Network)
				s := n.Network
				switch {
				case !n.Known:
					fmt.Fprintln(w, "network: not read yet")
				case !s.Online():
					fmt.Fprintln(w, "network: offline")
				default:
					gw := "?"
					if s.Gateway.IsValid() {
						gw = s.Gateway.String()
					}
					ssid := s.SSID
					if s.SSIDHidden {
						ssid = "(hidden by the OS: needs Location permission)"
					}
					fmt.Fprintf(w, "network: %s (%s) gateway %s router %s", s.Interface, s.Type, gw, orDash(s.RouterMAC))
					if s.Type == netinfo.TypeWiFi {
						fmt.Fprintf(w, " wifi %s", ssid)
					}
					fmt.Fprintln(w)
				}
				for _, p := range n.Policies {
					mark := " "
					if p.Name == n.Policy {
						mark = "*"
					}
					var does []string
					if p.Mode != "" {
						does = append(does, "mode "+p.Mode)
					}
					for g, m := range p.Select {
						does = append(does, g+" → "+m)
					}
					fmt.Fprintf(w, "%s %-16s %s\n", mark, p.Name, strings.Join(does, ", "))
				}
				if len(n.Policies) == 0 {
					fmt.Fprintln(w, "no network policies: linker netpolicy set --name Home --here --mode direct")
				}
			},
		},
		{
			Noun: "netpolicy", Verb: "set", DryRun: true, Aliases: []string{"network-policy set"},
			Summary: "add or replace a network policy: on matching networks, use this mode and/or these lines (not saved as your own choice; leaving the network restores yours)",
			Flags: []FlagSpec{
				{Name: "name", Kind: KindString, Required: true, Usage: "policy name, e.g. Home"},
				{Name: "here", Kind: KindBool, Usage: "match this network's router (needs no Location permission)"},
				{Name: "router", Kind: KindStrings, Usage: "router (gateway) MAC, e.g. a4:2b:b0:01:02:03"},
				{Name: "gateway", Kind: KindStrings, Usage: "gateway IP, e.g. 192.168.1.1"},
				{Name: "cidr", Kind: KindStrings, Usage: "this computer's address is in this range, e.g. 10.20.0.0/16"},
				{Name: "ssid", Kind: KindStrings, Usage: "Wi-Fi name (* and ? wildcards); macOS 14+ needs Location permission to read it"},
				{Name: "type", Kind: KindStrings, Usage: "wifi, ethernet or other", Enum: []string{"wifi", "ethernet", "other"}},
				{Name: "mode", Kind: KindString, Usage: "rule, global or direct", Enum: modes},
				{Name: "select", Kind: KindStrings, Usage: "Group=Member, e.g. Proxy=hk-03"},
			},
			Example: "linker netpolicy set --name Home --here --mode direct",
			Run: func(ctx context.Context, e *Env) (any, error) {
				pol := profile.NetworkPolicy{Name: e.Str("name"), Mode: e.Str("mode"),
					Match: netinfo.Matcher{Router: e.Strs("router"), SSID: e.Strs("ssid"), Type: e.Strs("type")}}
				for _, g := range e.Strs("gateway") {
					a, err := netip.ParseAddr(g)
					if err != nil {
						return nil, &api.Error{Code: api.CodeBadRequest, Message: fmt.Sprintf("gateway %q is not an IP address", g)}
					}
					pol.Match.Gateway = append(pol.Match.Gateway, a)
				}
				for _, c := range e.Strs("cidr") {
					p, err := netip.ParsePrefix(c)
					if err != nil {
						return nil, &api.Error{Code: api.CodeBadRequest, Message: fmt.Sprintf("cidr %q is not a range like 10.20.0.0/16", c)}
					}
					pol.Match.CIDR = append(pol.Match.CIDR, p)
				}
				for _, gm := range e.Strs("select") {
					g, m, ok := strings.Cut(gm, "=")
					if !ok || g == "" || m == "" {
						return nil, &api.Error{Code: api.CodeBadRequest, Message: fmt.Sprintf("select %q: want Group=Member", gm)}
					}
					if pol.Select == nil {
						pol.Select = map[string]string{}
					}
					pol.Select[g] = m
				}
				return do[api.Change](ctx, e, http.MethodPost, "/v1/network/policies", api.NetworkPolicyRequest{Policy: pol, Here: e.Bool("here"), DryRun: dry(e)})
			},
			Human: humanChange,
		},
		{
			Noun: "netpolicy", Verb: "remove", DryRun: true, Aliases: []string{"network-policy remove"}, Summary: "delete a network policy",
			Flags: []FlagSpec{{Name: "name", Kind: KindString, Required: true, Usage: "policy name"}},
			Run: func(ctx context.Context, e *Env) (any, error) {
				return do[api.Change](ctx, e, http.MethodPost, "/v1/network/policies", api.NetworkPolicyRequest{Remove: e.Str("name"), DryRun: dry(e)})
			},
			Human: humanChange,
		},
		{
			Noun: "conn", Verb: "close", Summary: "close one connection (--id) or all (--all)", DryRun: true,
			Aliases: []string{"connection close"},
			Flags: []FlagSpec{
				{Name: "id", Kind: KindString, Usage: "connection id from `linker conn list`"},
				{Name: "all", Kind: KindBool, Usage: "close every connection"},
			},
			Run: func(ctx context.Context, e *Env) (any, error) {
				return do[api.Change](ctx, e, http.MethodPost, "/v1/connections/close", api.CloseRequest{ID: e.Str("id"), All: e.Bool("all"), DryRun: dry(e)})
			},
			Human: humanChange,
		},
	}
}
