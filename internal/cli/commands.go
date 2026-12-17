package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"runtime"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/chenhg5/linker/internal/api"
	"github.com/chenhg5/linker/internal/core"
	"github.com/chenhg5/linker/internal/core/dual"
	"github.com/chenhg5/linker/internal/daemon"
	"github.com/chenhg5/linker/internal/export"
	"github.com/chenhg5/linker/internal/profile"
	"github.com/chenhg5/linker/internal/route"
)

// NewCore creates the proxy core for `linker daemon run`. main sets it so
// this package does not depend on a specific core.
var NewCore func() core.Core

// NewCores creates the other selectable cores by profile name
// ("mihomo"), given the daemon home. main sets it; nil means only the
// embedded core is available. OmniLink.
var NewCores func(home string) map[string]func() core.Core

// coresFor is NewCores for home, or nil.
func coresFor(home, label string) map[string]func() core.Core {
	if NewCores == nil {
		return nil
	}
	return OptionalDaemonCores(NewCores(home), label)
}

// OptionalDaemonCores attaches optional engine-specific Helper paths to
// factories, without changing the ordinary core implementations.
func OptionalDaemonCores(factories map[string]func() core.Core, label string) map[string]func() core.Core {
	if runtime.GOOS != "linux" {
		return factories
	}
	original, ok := factories[profile.CoreXray]
	if !ok || original == nil {
		return factories
	}
	out := make(map[string]func() core.Core, len(factories))
	for name, factory := range factories {
		out[name] = factory
	}
	out[profile.CoreXray] = func() core.Core {
		local := original()
		if local == nil {
			return nil
		}
		return wrapXrayTUN(local, label)
	}
	return out
}

// DaemonCore wraps the in-process core so enhanced mode can move it to the
// privileged core: the Linker Helper's socket on macOS/Linux, or a second
// in-process core when this Windows process is elevated (UAC).
func DaemonCore(local core.Core, label string) core.Core {
	return dual.New(local, platformRemote(local, label))
}

// sudoUID is the user who ran sudo, else the current user.
func sudoUID() int {
	if v, err := strconv.Atoi(os.Getenv("SUDO_UID")); err == nil && v > 0 {
		return v
	}
	return os.Getuid()
}

func call(ctx context.Context, e *Env, method, path string, in, out any) error {
	c, err := e.Client()
	if err != nil {
		return err
	}
	return c.Do(ctx, method, path, in, out)
}

// do sends a request and returns the decoded response.
func do[T any](ctx context.Context, e *Env, method, path string, in any) (any, error) {
	var out T
	err := call(ctx, e, method, path, in, &out)
	return out, err
}

// get returns a runFunc for a simple GET.
func get[T any](path string) runFunc {
	return func(ctx context.Context, e *Env) (any, error) {
		return do[T](ctx, e, http.MethodGet, path, nil)
	}
}

// readInput reads --file (or "-" for stdin) or falls back to --text.
func readInput(e *Env, fileFlag, textFlag string) (string, error) {
	if textFlag != "" {
		if t := e.Str(textFlag); t != "" {
			return t, nil
		}
	}
	f := e.Str(fileFlag)
	switch f {
	case "":
		return "", &api.Error{Code: api.CodeBadRequest, Message: "no input", Suggestion: "pass --" + fileFlag + " (use - for stdin)"}
	case "-":
		b, err := io.ReadAll(e.Stdin)
		return string(b), err
	}
	b, err := os.ReadFile(f)
	if err != nil {
		return "", &api.Error{Code: api.CodeNotFound, Message: err.Error()}
	}
	return string(b), nil
}

var dry = func(e *Env) bool { return e.Bool("dry-run") }

// urlFlags let an address that carries a secret (a subscription token)
// stay out of the command line, where ps and shell history see it.
var urlFlags = []FlagSpec{
	{Name: "url-file", Kind: KindString, Usage: "read the address from this file's first line instead (- for stdin): keeps a token out of the command line"},
}

// urlInput is --url, or the first line of --url-file; --url - reads it
// from stdin too. required says one of them must be given.
func urlInput(e *Env, required bool) (string, error) {
	u, f := strings.TrimSpace(e.Str("url")), strings.TrimSpace(e.Str("url-file"))
	if u != "" && f != "" {
		return "", &api.Error{Code: api.CodeBadRequest, Message: "both --url and --url-file given", Suggestion: "pass one of them"}
	}
	if u == "-" {
		f = "-"
	}
	if f != "" {
		var b []byte
		var err error
		if f == "-" {
			b, err = io.ReadAll(io.LimitReader(e.Stdin, 64<<10))
		} else {
			b, err = os.ReadFile(f)
		}
		if err != nil {
			return "", &api.Error{Code: api.CodeNotFound, Message: err.Error(), Suggestion: "--url-file names a file holding the address"}
		}
		u = ""
		for _, line := range strings.Split(string(b), "\n") {
			if line = strings.TrimSpace(line); line != "" {
				u = line
				break
			}
		}
		if u == "" {
			from := f
			if f == "-" {
				from = "stdin"
			}
			return "", &api.Error{Code: api.CodeBadRequest, Message: "no address in " + from, Suggestion: "put the address on the first line"}
		}
	}
	if u == "" && required {
		return "", &api.Error{Code: api.CodeBadRequest, Message: "--url is required", Suggestion: "pass --url, or --url-file (- for stdin) to keep a token out of the command line"}
	}
	return u, nil
}

func humanOverrides(w io.Writer, v any) {
	l := v.(api.OverrideList)
	if len(l.Overrides) == 0 {
		fmt.Fprintln(w, "no overrides")
		return
	}
	for i, o := range l.Overrides {
		state := "on"
		switch {
		case !o.On():
			state = "off"
		case !o.Active:
			state = "waiting (no such subscription)"
		}
		fmt.Fprintf(w, "%d. %s  [%s, %s]\n", i, o.Name, o.Scope, state)
		for _, wn := range o.Warnings {
			if wn.Node != "" {
				fmt.Fprintf(w, "     ! %s: %s\n", wn.Node, wn.Text)
			} else {
				fmt.Fprintf(w, "     ! %s\n", wn.Text)
			}
		}
	}
}

func humanOverrideChange(w io.Writer, v any) {
	c := v.(api.OverrideChange)
	humanChange(w, c.Change)
	d := c.Diff
	for _, n := range d.Insecure {
		fmt.Fprintf(w, "  ! %s: certificate checks turned off (anyone on the path can pose as the server)\n", n)
	}
	for _, n := range d.Nodes.Added {
		fmt.Fprintf(w, "  + node %s\n", n)
	}
	for _, n := range d.Nodes.Removed {
		fmt.Fprintf(w, "  - node %s\n", n)
	}
	for _, n := range d.Nodes.Changed {
		fmt.Fprintf(w, "  ~ node %s: %s %q -> %q\n", n.Name, n.Field, n.From, n.To)
	}
	for _, g := range d.Groups.Added {
		fmt.Fprintf(w, "  + group %s\n", g)
	}
	for _, g := range d.Groups.Removed {
		fmt.Fprintf(w, "  - group %s\n", g)
	}
	for _, g := range d.Groups.Members {
		if len(g.Added)+len(g.Removed) > 0 {
			fmt.Fprintf(w, "  ~ group %s: +%v -%v\n", g.Group, g.Added, g.Removed)
		}
		if g.OrderTo != nil {
			fmt.Fprintf(w, "  ↕ group %s order: %v -> %v\n", g.Group, g.OrderFrom, g.OrderTo)
		}
	}
	for _, r := range d.Rules.Added {
		fmt.Fprintf(w, "  + rule %d: %s\n", r.At, r.Line)
	}
	for _, r := range d.Rules.Removed {
		fmt.Fprintf(w, "  - rule %s\n", r)
	}
	for _, r := range d.Rules.Moved {
		fmt.Fprintf(w, "  ↕ rule %d -> %d: %s\n", r.From, r.To, r.Line)
	}
	for _, wn := range d.Warnings {
		fmt.Fprintf(w, "  ! override %q: %s\n", wn.Override, wn.Text)
	}
}

func humanCores(w io.Writer, v any) {
	list := v.(api.CoreList)
	for _, c := range list.Cores {
		mark := " "
		if c.Selected {
			mark = "*"
		}
		line := fmt.Sprintf("%s %s", mark, c.Name)
		if c.Version != "" {
			line += " " + c.Version
		}
		if c.Running {
			line += " (running)"
		}
		if !c.Available {
			line += " (unavailable: " + c.Detail + ")"
		}
		fmt.Fprintln(w, line)
	}
}

func humanChange(w io.Writer, v any) {
	var ch api.Change
	b, _ := json.Marshal(v)
	_ = json.Unmarshal(b, &ch)
	prefix := ""
	if ch.DryRun {
		prefix = "[dry-run] "
	}
	fmt.Fprintf(w, "%s%s", prefix, ch.Summary)
	if ch.Reloaded {
		fmt.Fprint(w, " (core reloaded)")
	}
	fmt.Fprintln(w)
	if ch.BackupID != "" {
		fmt.Fprintf(w, "  recovery point %s saved first; to undo: linker profile restore --backup %s --expect-revision %s, then --apply --preview <id>\n", ch.BackupID, ch.BackupID, ch.Revision)
	}
	marks := map[string]string{"add": "+", "remove": "-", "update": "~", "move": "↕"}
	for _, c := range ch.Changes {
		fmt.Fprintf(w, "  %s %s %s\n", marks[c.Action], strings.ReplaceAll(c.Kind, "_", " "), c.Name)
	}
	if ch.ChangesMore > 0 {
		fmt.Fprintf(w, "  … %d more\n", ch.ChangesMore)
	}
	for _, wn := range ch.Warnings {
		fmt.Fprintln(w, "warning:", wn)
	}
}

var commands []*Command

func init() {
	// Keep registration in the established order: schema and help consume
	// the same table. Each command is declared once in its domain.
	commands = slices.Concat(
		daemonRuntimeCommands(),
		nodeMutationCommands(),
		settingsCommands(),
		networkRoutingCommands(),
		nodeRoutingCommands(),
		observationCommands(),
		groupCommands(),
		subscriptionCommands(),
		updateCommands(),
		siteCommands(),
		ruleCommands(),
		profileCommands(),
		runtimeTailCommands(),
	)
	commands = append(commands, webdavCommands()...)
	addIfExists()
	addExamples()
}

// SchemaVersion is the version of linker schema's shape. It changes only
// when a field is removed or changes meaning; new fields keep it.
const SchemaVersion = 1

func schemaRun(ctx context.Context, e *Env) (any, error) {
	cmds := commands
	if c := strings.TrimSpace(e.Str("command")); c != "" {
		cmd, rest := find(strings.Fields(c))
		if cmd == nil || len(rest) > 0 {
			return nil, &api.Error{Code: api.CodeNotFound, Message: fmt.Sprintf("no command %q", c), Suggestion: "`linker schema --brief` lists the commands"}
		}
		cmds = []*Command{cmd}
	} else if n := strings.TrimSpace(e.Str("noun")); n != "" {
		cmds = nounCommands(n)
		for _, c := range commands {
			if c.Verb == "" && c.Noun == n {
				cmds = append(cmds, c)
			}
		}
		if len(cmds) == 0 {
			return nil, &api.Error{Code: api.CodeNotFound, Message: fmt.Sprintf("no noun %q", n), Suggestion: "`linker schema --brief` lists the commands"}
		}
	}
	out := map[string]any{
		"schema_version": SchemaVersion,
		"exit_codes": map[string]int{
			"ok": ExitOK, "internal": ExitInternal, "usage": ExitUsage, "not_found": ExitNotFound,
			"auth": ExitAuth, "invalid_or_conflict": ExitInvalid, "unavailable": ExitUnavailable,
			"unsupported": ExitUnsupported, "dry_run_ok": ExitDryRun,
		},
	}
	if e.Bool("brief") {
		type brief struct {
			Noun    string `json:"noun"`
			Verb    string `json:"verb,omitempty"`
			Summary string `json:"summary"`
			DryRun  bool   `json:"dry_run,omitempty"`
		}
		var list []brief
		for _, c := range cmds {
			list = append(list, brief{c.Noun, c.Verb, c.Summary, c.DryRun})
		}
		out["commands"] = list
		return out, nil
	}
	out["commands"] = cmds
	// Rule types are what rule commands take; leave them out of a part
	// that has none.
	if len(cmds) == len(commands) || slices.ContainsFunc(cmds, func(c *Command) bool { return c.Noun == "rule" }) {
		out["rule_types"] = profile.RuleTypes
	}
	return out, nil
}

// siteCategories are the ids site route --category takes.
func siteCategories() []string {
	var out []string
	for _, c := range daemon.SiteCategories {
		out = append(out, c.ID)
	}
	return out
}

func bytes(n int64) string {
	switch {
	case n >= 1<<30:
		return fmt.Sprintf("%.1f GB", float64(n)/(1<<30))
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.1f KB", float64(n)/(1<<10))
	}
	return fmt.Sprintf("%d B", n)
}

func humanStatus(w io.Writer, v any) {
	s := v.(api.Status)
	state := "stopped"
	if s.Running {
		state = "running"
	}
	fmt.Fprintf(w, "linker %s · %s %s · core %s\n", s.Version, s.Core, s.CoreVersion, state)
	fmt.Fprintf(w, "mode %s · proxy %s · %d nodes · revision %s\n", s.Mode, s.Listen, s.Nodes, s.Revision)
	if s.SystemProxy != nil {
		sp := "off"
		if s.SystemProxy.Enabled {
			sp = "on → " + s.SystemProxy.Server
		}
		fmt.Fprintf(w, "system proxy %s\n", sp)
	}
	for _, g := range s.Groups {
		now := g.Selected
		if g.Now != "" && g.Now != g.Selected {
			now += " → " + g.Now
		}
		fmt.Fprintf(w, "  %-16s %-9s %s\n", g.Name, g.Type, now)
	}
	if s.HelperStale {
		fmt.Fprintln(w, "helper: outdated: the core runs in a Linker Helper whose code differs from this Linker's, so this version's changes to it are not active; update it with `linker helper update` (the system asks for the administrator password; Linker connects again by itself)")
	}
	if rd := s.RuleData; rd != nil && len(rd.Pending) > 0 {
		names := strings.Join(rd.Pending, ", ")
		switch {
		case rd.Downloading:
			fmt.Fprintf(w, "rule data: downloading %s (rules that use it match nothing until it arrives)\n", names)
		case rd.Error != "":
			fmt.Fprintf(w, "rule data: %s not downloaded yet: %s (retried every minute, directly then through Linker; `linker ruleset update` tries now)\n", names, rd.Error)
		default:
			fmt.Fprintf(w, "rule data: waiting to download %s\n", names)
		}
	}
	if s.LastError != "" {
		fmt.Fprintln(w, "last error:", s.LastError)
	}
}

// modes are the outbound modes (profile mode, netpolicy mode).
var modes = []string{"rule", "global", "direct"}

func humanNodes(w io.Writer, v any) {
	list := v.(api.NodeList)
	missing := 0
	for _, n := range list.Nodes {
		mark := ""
		if n.MissingCredentials {
			mark = "  [missing credentials]"
			missing++
		}
		fmt.Fprintf(w, "%-28s %-12s %s:%d  %s%s\n", n.Name, n.Type, n.Server, n.Port, n.Source, mark)
	}
	if missing > 0 {
		fmt.Fprintln(w, "missing credentials: restored without a password or key; it refuses connections until you import its share link again (linker node import --url -)")
	}
	if list.Truncated {
		fmt.Fprintf(w, "… %d more (%d match; raise --limit or narrow with --q)\n", list.Total-len(list.Nodes), list.Total)
	}
}

// nodeSource maps node list --source to the API's source id: manual is
// the lines added by hand, a bare name is that subscription.
func nodeSource(v string) string {
	switch {
	case v == "" || v == "all":
		return ""
	case v == "manual" || v == "profile" || strings.HasPrefix(v, "subscription:"):
		if v == "manual" {
			return "profile"
		}
		return v
	default:
		return "subscription:" + v
	}
}

func humanGroups(w io.Writer, v any) {
	for _, g := range v.([]core.GroupState) {
		members := g.Members
		if len(g.Scores) > 0 {
			members = nil
			for _, m := range g.Members {
				sc, ok := g.Scores[m]
				members = append(members, m+" "+humanScore(sc, ok))
			}
		}
		fmt.Fprintf(w, "%s (%s) → %s\n    %s\n", g.Name, g.Type, g.Selected, strings.Join(members, " · "))
		if sw := g.LastSwitch; sw != nil && sw.From == "" {
			fmt.Fprintf(w, "    first chose %s at %s: %s\n", sw.To, sw.At.Local().Format("15:04"), sw.Reason)
		} else if sw != nil {
			fmt.Fprintf(w, "    last switch %s: %s → %s, %s\n", sw.At.Local().Format("15:04"), sw.From, sw.To, sw.Reason)
		}
		if g.SiteMoves > 0 {
			fmt.Fprintf(w, "    %d site(s) moved to a faster line for them in the last hour\n", g.SiteMoves)
		}
	}
}

// humanScore is a smart group member's score: why it is down first;
// "just started" rather than a rate from too few results; no latency
// when nothing got through.
func humanScore(sc core.MemberScore, ok bool) string {
	switch {
	case !ok || sc.Samples == 0:
		return "(not tested)"
	case sc.Down && sc.DownReason == "failures":
		return fmt.Sprintf("%d, down: %d connection failures in a row", sc.Score, sc.Failures)
	case sc.Down && sc.DownReason == "check":
		return fmt.Sprintf("%d, down: health check failed", sc.Score)
	case sc.Down:
		return fmt.Sprintf("%d, down", sc.Score)
	}
	var parts []string
	if sc.Few {
		parts = append(parts, "just started")
	} else {
		parts = append(parts, fmt.Sprintf("%.0f%%", 100*sc.SuccessRate))
	}
	if sc.LatencyMS > 0 {
		parts = append(parts, fmt.Sprintf("%d ms", sc.LatencyMS))
	}
	return fmt.Sprintf("%d (%s)", sc.Score, strings.Join(parts, ", "))
}

func humanGroupProbe(w io.Writer, v any) {
	p := v.(api.GroupProbe)
	prefix := ""
	if p.DryRun {
		prefix = "[dry-run] "
	}
	fmt.Fprintf(w, "%s%s through %s (%s, scored as %s)\n", prefix, p.Dest, p.Group, p.Kind, p.Key)
	if p.Pick != "" {
		fmt.Fprintf(w, "Auto uses %s: %s\n", p.Pick, p.PickReason)
	} else {
		fmt.Fprintf(w, "Auto has no member for it yet: %s\n", p.PickReason)
	}
	switch {
	case p.DryRun:
	case p.Fastest == "":
		fmt.Fprintln(w, "every member failed")
	case p.Fastest == p.Pick:
		fmt.Fprintf(w, "fastest: %s (Auto agrees)\n", p.Fastest)
	default:
		fmt.Fprintf(w, "fastest: %s (Auto uses %s)\n", p.Fastest, p.Pick)
	}
	for _, m := range p.Members {
		mark := " "
		if m.Member == p.Pick {
			mark = "*"
		}
		state := ""
		if m.Down {
			state = "  down for it"
		}
		switch {
		case p.DryRun:
			fmt.Fprintf(w, "%s %-28s  score %3d%s\n", mark, m.Member, m.Score, state)
		case m.Error != "":
			fmt.Fprintf(w, "%s %-28s  ✗ %s  (score %d%s)\n", mark, m.Member, m.Error, m.Score, state)
		default:
			fmt.Fprintf(w, "%s %-28s %5d ms  (score %d%s)\n", mark, m.Member, m.MS, m.Score, state)
		}
	}
}

func humanTest(w io.Writer, v any) {
	r := v.(api.TestResult)
	for _, d := range r.Results {
		if d.Error != "" {
			fmt.Fprintf(w, "%-28s  ✗ %s\n", d.Name, d.Error)
		} else {
			fmt.Fprintf(w, "%-28s %5d ms\n", d.Name, d.MS)
		}
	}
}

func humanRules(w io.Writer, v any) {
	for i, r := range v.(api.RuleList).Rules {
		switch {
		case r.Error != "":
			fmt.Fprintf(w, "%3d  %s  (error: %s)\n", i, r.Line, r.Error)
		case r.Source == api.RuleSourceDevice:
			fmt.Fprintf(w, "%3d  %s  (device)\n", i, r.Line)
		default:
			fmt.Fprintf(w, "%3d  %s\n", i, r.Line)
		}
	}
}

func humanRuleTypes(w io.Writer, v any) {
	rt := v.(api.RuleTypes)
	for _, t := range rt.Types {
		ex := t.Example
		if t.NoResolve {
			ex += "  [no-resolve]"
		}
		fmt.Fprintf(w, "%-15s %-9s %s\n", t.Type, t.Kind, ex)
	}
	fmt.Fprintf(w, "\npolicies:  %s\n", strings.Join(rt.Policies, ", "))
	if len(rt.RuleSets) > 0 {
		fmt.Fprintf(w, "rule sets: %s\n", strings.Join(rt.RuleSets, ", "))
	}
}

// exportWritten is `node export --output`: the result (content included)
// and where it went.
type exportWritten struct {
	export.Result
	Output string `json:"output"`
	DryRun bool   `json:"dry_run,omitempty"`
}

// writeFileMode writes data atomically with mode (0600 for exports with
// secrets).
func writeFileMode(path string, data []byte, mode os.FileMode) error {
	tmp := path + ".tmp"
	err := os.WriteFile(tmp, data, mode)
	if err == nil {
		err = os.Chmod(tmp, mode)
	}
	if err == nil {
		err = os.Rename(tmp, path)
	}
	if err != nil {
		_ = os.Remove(tmp) // no half-written file left behind
	}
	return err
}

// dnsView is `dns show`.
type dnsView struct {
	Direct []string                     `json:"direct"`
	Remote []string                     `json:"remote"`
	Hosts  map[string]profile.HostValue `json:"hosts"`
	Policy []profile.DNSPolicy          `json:"policy"`
}

func humanDNS(w io.Writer, v any) {
	d := v.(dnsView)
	fmt.Fprintf(w, "direct  %s\n", strings.Join(d.Direct, " "))
	fmt.Fprintf(w, "remote  %s\n", strings.Join(d.Remote, " "))
	names := make([]string, 0, len(d.Hosts))
	for n := range d.Hosts {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		fmt.Fprintf(w, "host    %s → %s\n", n, strings.Join(d.Hosts[n], " "))
	}
	for _, p := range d.Policy {
		fmt.Fprintf(w, "policy  %s → %s\n", p.Match, p.Server)
	}
}

// editDNS changes hosts or DNS policies through the settings API.
func editDNS(ctx context.Context, e *Env, edit func(*api.Settings) error) (any, error) {
	var cur api.Settings
	if err := call(ctx, e, http.MethodGet, "/v1/settings", nil, &cur); err != nil {
		return nil, err
	}
	if cur.DNSHosts == nil {
		cur.DNSHosts = map[string]profile.HostValue{}
	}
	if cur.DNSPolicy == nil {
		cur.DNSPolicy = []profile.DNSPolicy{}
	}
	if err := edit(&cur); err != nil {
		return nil, err
	}
	return do[api.Change](ctx, e, http.MethodPatch, "/v1/settings", api.SettingsPatch{DNSHosts: &cur.DNSHosts, DNSPolicy: &cur.DNSPolicy, DryRun: dry(e)})
}

func humanDNSQuery(w io.Writer, v any) {
	r := v.(api.DNSQueryResult)
	server := r.Server
	if r.Address != "" && r.Address != r.Server {
		server += " (" + r.Address + ")"
	}
	if r.Via != "" {
		server += " via " + r.Via
	}
	fmt.Fprintf(w, "query   %s %s\n", r.Name, r.Type)
	fmt.Fprintf(w, "server  %s\n", server)
	if r.Match != "" {
		fmt.Fprintf(w, "match   %s\n", r.Match)
	}
	fmt.Fprintf(w, "why     %s\n", r.Reason)
	switch {
	case r.Live && len(r.Answers) == 0:
		fmt.Fprintf(w, "answer  none (%s)\n", r.Rcode)
	case r.Live:
		for i, a := range r.Answers {
			label := "answer "
			if i > 0 {
				label = "       "
			}
			fmt.Fprintf(w, "%s %s %s ttl %d\n", label, a.Type, a.Data, a.TTL)
		}
	case len(r.Hosts) > 0:
		fmt.Fprintf(w, "answer  %s (dns.hosts)\n", strings.Join(r.Hosts, " "))
	}
	if r.FakeIP {
		fmt.Fprintln(w, "fake ip yes: apps get an address Linker maps back to the name")
	} else {
		fmt.Fprintln(w, "fake ip no")
	}
	if r.LiveError != "" {
		fmt.Fprintf(w, "note    %s\n", r.LiveError)
	}
	for _, u := range r.Uncertain {
		fmt.Fprintf(w, "note    not checked offline: %s\n", u)
	}
}

func humanExplain(w io.Writer, v any) {
	ex := v.(route.Explanation)
	if ex.Listener != "" {
		fmt.Fprintf(w, "in     listener %s\n", ex.Listener)
	}
	if ex.Rule != "" {
		if ex.SubRule != "" {
			fmt.Fprintf(w, "rule   %s (sub-rule table %s)\n", ex.Rule, ex.SubRule)
		} else {
			fmt.Fprintf(w, "rule   %s\n", ex.Rule)
		}
	} else {
		fmt.Fprintf(w, "mode   %s\n", ex.Mode)
	}
	if ex.Note != "" {
		fmt.Fprintf(w, "note   %s\n", ex.Note)
	}
	fmt.Fprintf(w, "route  %s\n", strings.Join(ex.Chain, " → "))
	if len(ex.Via) > 0 {
		fmt.Fprintf(w, "via    %s → %s\n", strings.Join(ex.Via, " → "), ex.Node)
	}
	for _, u := range ex.Uncertain {
		fmt.Fprintf(w, "note   rule %d %q not evaluated: %s\n", u.Index, u.Rule, u.Note)
	}
	for _, s := range ex.Steps {
		rule := s.Rule
		if s.Table != "" {
			rule = s.Table + ": " + rule
		}
		if s.Note != "" {
			rule += "  (" + s.Note + ")"
		}
		fmt.Fprintf(w, "  %3d %-9s %s\n", s.Index, s.Result, rule)
	}
}

func humanSubRules(w io.Writer, v any) {
	ts := v.([]api.SubRuleTable)
	if len(ts) == 0 {
		fmt.Fprintln(w, "no sub-rule tables")
	}
	for _, t := range ts {
		used := []string{}
		for _, l := range t.Listeners {
			used = append(used, "listener "+l)
		}
		if t.SubRules > 0 {
			used = append(used, fmt.Sprintf("%d SUB-RULE rule(s)", t.SubRules))
		}
		if len(used) == 0 {
			used = append(used, "unused")
		}
		fmt.Fprintf(w, "%s (%s)\n", t.Name, strings.Join(used, ", "))
		for i, r := range t.Rules {
			fmt.Fprintf(w, "  %3d %s\n", i, r)
		}
		if n := len(t.Rules); n == 0 || !strings.HasPrefix(strings.ToUpper(t.Rules[n-1]), "MATCH,") {
			fmt.Fprintln(w, "      (no MATCH: falls back to the main rules)")
		}
	}
}

func humanListeners(w io.Writer, v any) {
	l := v.(api.ListenerList)
	if len(l.Listeners) == 0 {
		fmt.Fprintln(w, "no listeners")
	}
	for _, x := range l.Listeners {
		route := "main rules"
		switch {
		case x.Rules != "":
			route = "sub-rules " + x.Rules
		case x.Policy != "":
			route = "policy " + x.Policy
		}
		users := ""
		if n := len(x.Users); n > 0 {
			users = fmt.Sprintf("  %d user(s)", n)
		}
		fmt.Fprintf(w, "%-16s %-6s %-22s %s%s\n", x.Name, x.Type, x.Listen, route, users)
	}
	if len(l.SubRules) > 0 {
		fmt.Fprintf(w, "sub-rule tables: %s\n", strings.Join(l.SubRules, ", "))
	}
	for _, wn := range l.Warnings {
		fmt.Fprintln(w, "warning:", wn)
	}
}

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

// subEditFlags are the flags of sub set and sub preview.
func subEditFlags() []FlagSpec {
	return []FlagSpec{
		{Name: "name", Kind: KindString, Required: true, Usage: "subscription name"},
		{Name: "interval", Kind: KindString, Usage: "auto-update interval, e.g. 12h; 0 for manual"},
		{Name: "filter", Kind: KindString, Usage: `keep only nodes whose name matches this regex ("" for all)`},
		{Name: "exclude", Kind: KindString, Usage: `drop nodes whose name matches this regex ("" for none)`},
		{Name: "rename", Kind: KindStrings, Usage: "rename nodes: PATTERN=>REPLACEMENT (regex; $1 for groups), in order; replaces the current renames"},
		{Name: "no-rename", Kind: KindBool, Usage: "remove all renames"},
		{Name: "flag", Kind: KindBool, Usage: "put the country's flag before node names"},
		{Name: "no-flag", Kind: KindBool, Usage: "stop adding flags"},
	}
}

// subEdit builds a SubscriptionSet from the flags given.
func subEdit(e *Env) (api.SubscriptionSet, error) {
	req := api.SubscriptionSet{Name: e.Str("name")}
	for _, k := range []string{"interval", "filter", "exclude"} {
		if e.Has(k) {
			v := e.Str(k)
			switch k {
			case "interval":
				req.Interval = &v
			case "filter":
				req.Filter = &v
			case "exclude":
				req.Exclude = &v
			}
		}
	}
	if e.Has("rename") || e.Bool("no-rename") {
		rules := []profile.RenameRule{}
		for _, r := range e.Strs("rename") {
			pat, rep, ok := strings.Cut(r, "=>")
			if !ok || pat == "" {
				return req, &api.Error{Code: api.CodeBadRequest, Message: fmt.Sprintf("rename %q: want PATTERN=>REPLACEMENT", r)}
			}
			rules = append(rules, profile.RenameRule{Pattern: pat, Replace: rep})
		}
		req.Rename = &rules
	}
	switch {
	case e.Bool("flag"):
		t := true
		req.Flag = &t
	case e.Bool("no-flag"):
		f := false
		req.Flag = &f
	}
	return req, nil
}

func humanNotifications(w io.Writer, v any) {
	n := v.(api.Notifications)
	var on []string
	for _, c := range api.NoteCategories {
		state := "off"
		if n.Settings[c] {
			state = "on"
		}
		on = append(on, c+" "+state)
	}
	fmt.Fprintf(w, "notifications: %s\n", strings.Join(on, ", "))
	for _, x := range n.Recent {
		fmt.Fprintf(w, "%4d  %s  %-12s %s\n", x.ID, x.Time.Local().Format("01-02 15:04"), x.Category, x.Text)
	}
}

func humanTemp(w io.Writer, v any) {
	rs := v.(api.TempRules).Rules
	if len(rs) == 0 {
		fmt.Fprintln(w, "no temporary rules")
		return
	}
	for _, r := range rs {
		left := time.Until(r.Expires).Round(time.Minute)
		fmt.Fprintf(w, "%s  %s  ends %s (in %s)\n", r.ID, r.Text, r.Expires.Local().Format("Jan 2 15:04"), left)
	}
}

// moduleResult is a preview and what applying it did (--yes).
type moduleResult struct {
	Preview api.ModulePreview `json:"preview"`
	Change  *api.Change       `json:"change,omitempty"`
}

func humanModules(w io.Writer, v any) {
	ms := v.(api.ModuleList).Modules
	if len(ms) == 0 {
		fmt.Fprintln(w, "no modules")
		return
	}
	for i, m := range ms {
		state := "off"
		if m.Enabled {
			state = "on"
		}
		fmt.Fprintf(w, "%d. %s [%s]  %d rules", i+1, m.Name, state, len(m.Rules))
		if m.Hosts+m.DNSPolicy > 0 {
			fmt.Fprintf(w, ", %d hosts, %d DNS servers", m.Hosts, m.DNSPolicy)
		}
		fmt.Fprintf(w, " · %s", m.Source)
		if m.Remote {
			fmt.Fprintf(w, " every %s", m.Interval)
		}
		fmt.Fprintln(w)
		if len(m.LeftOut) > 0 {
			fmt.Fprintf(w, "   %d rules not used now (a rule list not subscribed?)\n", len(m.LeftOut))
		}
		if m.LastError != "" {
			fmt.Fprintf(w, "   error: %s\n", m.LastError)
		}
		if u := m.Update; u != nil {
			fmt.Fprintf(w, "   newer version: +%d -%d rules; look: linker module update --name %q; apply: linker module apply --preview %s\n", len(u.RulesAdded), len(u.RulesRemoved), m.Name, u.PreviewID)
		}
	}
}

func humanModulePreview(w io.Writer, pv api.ModulePreview) {
	if pv.Unchanged {
		fmt.Fprintf(w, "%s: no newer version\n", pv.Name)
		return
	}
	fmt.Fprintf(w, "%s (%s): %d rules, %d hosts, %d DNS servers\n", pv.Name, pv.Kind, pv.Rules, pv.Hosts, pv.DNSPolicy)
	if len(pv.Sites) > 0 {
		more := ""
		if pv.SitesMore > 0 {
			more = fmt.Sprintf(" and %d more", pv.SitesMore)
		}
		fmt.Fprintf(w, "routes: %s%s\n", strings.Join(pv.Sites, ", "), more)
	}
	if len(pv.Overrides) > 0 {
		fmt.Fprintf(w, "decides instead of your routes for: %s\n", strings.Join(pv.Overrides, ", "))
	}
	for _, r := range pv.RulesAdded {
		fmt.Fprintf(w, "+ %s\n", r)
	}
	for _, r := range pv.RulesRemoved {
		fmt.Fprintf(w, "- %s\n", r)
	}
	if len(pv.HostsChanged) > 0 {
		fmt.Fprintf(w, "hosts changed: %s\n", strings.Join(pv.HostsChanged, ", "))
	}
	if len(pv.DNSChanged) > 0 {
		fmt.Fprintf(w, "DNS servers changed: %s\n", strings.Join(pv.DNSChanged, ", "))
	}
	for _, sk := range pv.Skipped {
		where := "[" + sk.Section + "]"
		if sk.Line > 0 {
			where += fmt.Sprintf(" line %d", sk.Line)
		} else if sk.Lines > 0 {
			where += fmt.Sprintf(" (%d lines)", sk.Lines)
		}
		fmt.Fprintf(w, "skipped %s: %s\n", where, sk.Reason)
	}
}

func humanModuleResult(w io.Writer, v any) {
	switch x := v.(type) {
	case api.ModulePreview:
		humanModulePreview(w, x)
		if x.PreviewID != "" {
			fmt.Fprintf(w, "apply: linker module apply --preview %s\n", x.PreviewID)
		}
	case moduleResult:
		humanModulePreview(w, x.Preview)
		if x.Change != nil {
			humanChange(w, *x.Change)
		}
	}
}

func humanAutoBackup(w io.Writer, v any) {
	a := v.(api.AutoBackup)
	if !a.Supported {
		fmt.Fprintln(w, "scheduled backups are not made here")
		return
	}
	state := "off"
	if a.Enabled {
		state = "on"
	}
	only := ""
	if a.OnlyWhenChanged {
		only = ", only when the configuration changed"
	}
	fmt.Fprintf(w, "scheduled backups: %s, every %s, keep %d%s (%d kept now)\n", state, a.Interval, a.Keep, only, a.Backups)
	if a.LastRun != nil {
		fmt.Fprintf(w, "last backup: %s\n", a.LastRun.Local().Format("2006-01-02 15:04"))
	}
	if a.NextRun != nil {
		fmt.Fprintf(w, "next: %s\n", a.NextRun.Local().Format("2006-01-02 15:04"))
	}
	if a.LastError != "" {
		fmt.Fprintf(w, "last attempt failed (%d in a row): %s\n", a.Failures, a.LastError)
	}
}
