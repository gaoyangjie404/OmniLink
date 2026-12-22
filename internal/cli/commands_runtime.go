package cli

import (
	"github.com/chenhg5/linker/internal/profile"

	"context"
	"fmt"
	"github.com/chenhg5/linker/internal/api"
	"github.com/chenhg5/linker/internal/client"
	"github.com/chenhg5/linker/internal/core/remote"
	"github.com/chenhg5/linker/internal/daemon"
	"github.com/chenhg5/linker/internal/helper"
	"github.com/chenhg5/linker/internal/mcp"
	"github.com/chenhg5/linker/internal/skill"
	"github.com/chenhg5/linker/internal/version"
	"io"
	"log"
	"net/http"
	"os"
	"os/user"
	"strconv"
	"time"
)

func daemonRuntimeCommands() []*Command {
	return []*Command{
		{
			Noun: "daemon", Verb: "run", Local: true,
			Summary: "run linkerd in the foreground: owns the profile, drives the core, serves the local API",
			Flags: []FlagSpec{
				{Name: "addr", Kind: KindString, Default: defaultAPIAddr(), Usage: "API listen address (loopback)"},
				{Name: "helper-label", Kind: KindString, Default: defaultHelperLabel(), Usage: "the Linker Helper to use for enhanced mode"},
				{Name: "no-updates", Kind: KindBool, Usage: "never look for Linker releases (a package manager updates this Linker, as on OpenWrt)"},
				{Name: "web-addr", Kind: KindString, Usage: "also serve the web UI here for browsers on the LAN, behind `linker web password`: address:port, or interface:port for that interface's address (a router: br-lan:9099)"},
				{Name: "server", Kind: KindBool, Usage: "runs as a server's service without a desktop (set by `linker server install`): the web UI hides the system proxy, launch at login and the menu bar"},
			},
			Run: func(ctx context.Context, e *Env) (any, error) {
				// One Linker per home (internal/instance): when one runs,
				// hand over to it instead of failing on its ports.
				lock, held, err := claimDaemon(ctx, e.Home)
				if err != nil {
					return nil, err
				}
				if held != nil {
					return held, nil
				}
				defer lock.Release()
				if NewCore == nil {
					return nil, &api.Error{Code: api.CodeUnsupported, Message: "this build has no proxy core"}
				}
				noUpdates := ""
				if e.Bool("no-updates") {
					noUpdates = "this Linker is updated by its package manager"
				}
				s, err := daemon.New(daemon.Config{Home: e.Home, Core: DaemonCore(NewCore(), e.Str("helper-label")), Cores: coresFor(e.Home, e.Str("helper-label")),
					HelperSetup: helperSetup(e.Str("helper-label")), InstallHelper: helperInstaller(e.Str("helper-label")), NoUpdates: noUpdates, Server: e.Bool("server")})
				if err != nil {
					return nil, err
				}
				log.SetOutput(os.Stderr)
				daemon.CaptureLog(s)
				return nil, daemon.Run(ctx, s, daemon.RunOptions{Addr: e.Str("addr"), WebAddr: e.Str("web-addr")})
			},
		},
		{
			Noun: "helper", Verb: "run", Local: true,
			Summary: "run the Linker Helper (as root): the core for enhanced mode, served to one user on a local socket",
			Flags: []FlagSpec{
				{Name: "label", Kind: KindString, Default: defaultHelperLabel(), Usage: "service label; sets the socket and folder"},
				{Name: "owner-uid", Kind: KindInt, Default: "-1", Usage: "the user allowed to connect (default: the user who ran sudo)"},
				{Name: "socket", Kind: KindString, Usage: "override the socket path"},
				{Name: "dir", Kind: KindString, Usage: "override the helper's folder"},
				{Name: "owner-home", Kind: KindString, Usage: "override the owner's home folder (config files must be inside it)"},
				{Name: "managed", Kind: KindBool, Usage: "macOS: run as the Helper the app registered with SMAppService (from the app bundle): it finds its owner itself, replaces a Helper installed the old way, and can be restarted by its owner"},
			},
			Run: func(ctx context.Context, e *Env) (any, error) {
				if NewCore == nil {
					return nil, &api.Error{Code: api.CodeUnsupported, Message: "this build has no proxy core"}
				}
				if e.Bool("managed") {
					return nil, runManagedHelper(ctx, e.Str("label"))
				}
				uid := e.Int("owner-uid")
				if uid < 0 {
					uid = sudoUID()
				}
				home := e.Str("owner-home")
				if home == "" {
					u, err := user.LookupId(strconv.Itoa(uid))
					if err != nil {
						return nil, &api.Error{Code: api.CodeBadRequest, Message: fmt.Sprintf("owner uid %d: %v", uid, err), Suggestion: "pass --owner-uid"}
					}
					home = u.HomeDir
				}
				paths := helper.PathsFor(e.Str("label"))
				if v := e.Str("socket"); v != "" {
					paths.Socket = v
				}
				if v := e.Str("dir"); v != "" {
					paths.Dir = v
				}
				if paths.Socket == "" {
					return nil, &api.Error{Code: api.CodeUnsupported, Message: "the Linker Helper runs on macOS and Linux"}
				}
				log.SetOutput(os.Stderr)
				return nil, helper.Serve(ctx, helper.Options{Socket: paths.Socket, Dir: paths.Dir, OwnerUID: uid, OwnerHome: home, Core: NewCore()})
			},
		},
		{
			Noun: "helper", Verb: "install", Local: true,
			Summary: "install the Linker Helper as a system service for enhanced mode (macOS, or Linux with systemd; needs sudo); installing again upgrades it",
			Flags: []FlagSpec{
				{Name: "label", Kind: KindString, Default: defaultHelperLabel(), Usage: "service label (the preview app uses " + helper.PreviewLabel + ")"},
				{Name: "owner-uid", Kind: KindInt, Default: "-1", Usage: "the user allowed to use it (default: the user who ran sudo)"},
			},
			Example: "sudo linker helper install",
			Run: func(ctx context.Context, e *Env) (any, error) {
				uid := e.Int("owner-uid")
				if uid < 0 {
					uid = sudoUID()
				}
				if err := helper.Install(e.Str("label"), uid); err != nil {
					return nil, &api.Error{Code: api.CodeUnavailable, Message: err.Error(), Suggestion: "run it with sudo, or turn on enhanced mode in the app (it asks for the administrator password)"}
				}
				return map[string]any{"installed": true, "label": e.Str("label"), "owner_uid": uid, "socket": helper.PathsFor(e.Str("label")).Socket}, nil
			},
		},
		{
			Noun: "helper", Verb: "set-owner", Local: true,
			Summary: "macOS, the Helper registered by the app: make another user its owner (the only user it serves; needs sudo); it restarts",
			Flags: []FlagSpec{
				{Name: "label", Kind: KindString, Default: defaultHelperLabel(), Usage: "service label"},
				{Name: "uid", Kind: KindInt, Default: "-1", Usage: "the new owner's user id (default: the user who ran sudo)"},
			},
			Example: "sudo linker helper set-owner",
			Run: func(ctx context.Context, e *Env) (any, error) {
				uid := e.Int("uid")
				if uid < 0 {
					uid = sudoUID()
				}
				if uid <= 0 {
					return nil, &api.Error{Code: api.CodeBadRequest, Message: "the owner must be a user, not root", Suggestion: "pass --uid, or run it with sudo from that user's account"}
				}
				if err := helper.SetOwner(e.Str("label"), uid); err != nil {
					return nil, &api.Error{Code: api.CodeUnavailable, Message: err.Error(), Suggestion: "run it with sudo"}
				}
				return map[string]any{"label": e.Str("label"), "owner_uid": uid}, nil
			},
		},
		{
			Noun: "helper", Verb: "uninstall", Local: true,
			Summary: "remove the Linker Helper service (needs sudo); enhanced mode stops working until it is installed again",
			Flags:   []FlagSpec{{Name: "label", Kind: KindString, Default: defaultHelperLabel(), Usage: "service label"}},
			Run: func(ctx context.Context, e *Env) (any, error) {
				if err := helper.Uninstall(e.Str("label")); err != nil {
					return nil, &api.Error{Code: api.CodeUnavailable, Message: err.Error(), Suggestion: "run it with sudo"}
				}
				return map[string]any{"installed": false, "label": e.Str("label")}, nil
			},
		},
		{
			Noun: "helper", Verb: "status", Local: true,
			Summary: "is the Linker Helper installed and answering?",
			Flags:   []FlagSpec{{Name: "label", Kind: KindString, Default: defaultHelperLabel(), Usage: "service label"}},
			Run: func(ctx context.Context, e *Env) (any, error) {
				p := helper.PathsFor(e.Str("label"))
				out := map[string]any{"label": e.Str("label"), "installed": helper.Installed(e.Str("label")), "socket": p.Socket, "answering": false}
				if p.Socket != "" {
					c := remote.Dial(p.Socket)
					pctx, cancel := context.WithTimeout(ctx, 2*time.Second)
					defer cancel()
					if err := c.Ping(pctx); err == nil {
						out["answering"] = true
						out["core_running"] = c.Running()
						out["version"], _ = c.LinkerVersionContext(pctx)
					} else {
						out["error"] = err.Error()
					}
				}
				return out, nil
			},
		},
		{
			Noun: "helper", Verb: "approve",
			Summary: "macOS 13+: open System Settings › General › Login Items & Extensions in the Linker app, where the Linker Helper bundled in the app is allowed (once); for when `linker status` says it waits for approval",
			Run: func(ctx context.Context, e *Env) (any, error) {
				return do[api.Status](ctx, e, http.MethodPost, "/v1/helper/approve", nil)
			},
			Human: humanStatus,
		},
		{
			Noun: "helper", Verb: "update",
			Summary: "have the Linker app install or update the Linker Helper (the system asks for the administrator password), then start the core in it again when enhanced mode is on; for when `linker status` says the helper is outdated",
			Run: func(ctx context.Context, e *Env) (any, error) {
				return do[api.Status](ctx, e, http.MethodPost, "/v1/helper/install", nil)
			},
			Human: humanStatus,
		},
		{
			Noun: "skill", Verb: "install", Local: true, DryRun: true,
			Summary: "install the Linker skill for Claude Code and Codex (~/.claude/skills, ~/.codex/skills)",
			Flags:   []FlagSpec{{Name: "agent", Kind: KindStrings, Usage: "claude, codex or all (default: all agents found on this computer)", Enum: []string{"claude", "codex", "all"}}},
			Run: func(ctx context.Context, e *Env) (any, error) {
				home, err := os.UserHomeDir()
				if err != nil {
					return nil, err
				}
				got, err := skill.Install(home, e.Strs("agent"), dry(e))
				if err != nil {
					return nil, &api.Error{Code: api.CodeBadRequest, Message: err.Error()}
				}
				return map[string]any{"dry_run": dry(e), "skills": got,
					"next": "start a new agent session so it loads the skill; check with `linker status`"}, nil
			},
		},
		{
			Noun: "skill", Verb: "show", Local: true, Summary: "print the Linker skill (SKILL.md)",
			Run: func(ctx context.Context, e *Env) (any, error) {
				_, err := e.Stdout.Write(skill.Content)
				return nil, err
			},
		},
		{
			Noun: "mcp", Local: true,
			Summary: "serve Linker to MCP clients over stdio (claude mcp add linker -- linker mcp)",
			Run: func(ctx context.Context, e *Env) (any, error) {
				// The daemon may start after the client: connect per call.
				call := func(ctx context.Context, method, path string, in, out any) error {
					c, err := client.New(e.Home)
					if err != nil {
						return err
					}
					return c.Do(ctx, method, path, in, out)
				}
				return nil, mcp.Serve(ctx, e.Stdin, e.Stdout, call)
			},
		},
		{
			Noun: "status", Summary: "daemon, core, mode, system proxy and groups at a glance",
			Flags: []FlagSpec{{Name: "brief", Kind: KindBool, Usage: "leave out each group's member list (member_count says how many): small with thousands of lines"}},
			Run: func(ctx context.Context, e *Env) (any, error) {
				path := "/v1/status"
				if e.Bool("brief") {
					path += "?brief=true"
				}
				return do[api.Status](ctx, e, http.MethodGet, path, nil)
			},
			Human: humanStatus,
		},
		{
			Noun: "web", Verb: "password", Local: true, DryRun: true,
			Summary: "set the password of the LAN web UI (daemon run --web-addr); asks for it, or reads one line from stdin",
			Flags:   []FlagSpec{{Name: "clear", Kind: KindBool, Usage: "remove the password: nobody can sign in"}},
			Example: "linker web password",
			Run:     webPassword, Human: humanWebPassword,
		},
		{
			Noun: "server", Verb: "install", Local: true, DryRun: true,
			Summary: "install Linker as a systemd service on a Linux server without a desktop, managed from a browser (needs root); run it again from a newer release to upgrade",
			Flags: []FlagSpec{
				{Name: "web-addr", Kind: KindString, Usage: "web UI address:port (default 0.0.0.0:9099, or the installed one); beyond loopback it needs a password; 127.0.0.1:9099 for a server on the internet (SSH tunnel or reverse proxy)"},
				{Name: "home-dir", Kind: KindString, Usage: "the service's data folder (default /var/lib/linker, or the installed one)"},
				{Name: "user", Kind: KindString, Usage: "the system user it runs as, created when missing (default linker)"},
				{Name: "bin", Kind: KindString, Usage: "where the binary is installed (default /usr/local/bin/linker)"},
				{Name: "password-stdin", Kind: KindBool, Usage: "read the web password from the first line of stdin (otherwise asked on a terminal when none is set)"},
			},
			Example:  "sudo linker server install",
			Examples: []string{"printf '%s\\n' \"$PW\" | sudo linker server install --password-stdin", "sudo linker server install --web-addr 127.0.0.1:9099", "linker server install --dry-run"},
			Run:      serverInstall, Human: humanServerResult,
		},
		{
			Noun: "server", Verb: "uninstall", Local: true, DryRun: true,
			Summary: "remove the systemd service `linker server install` made (needs root); keeps the data unless --purge",
			Flags:   []FlagSpec{{Name: "purge", Kind: KindBool, Usage: "also remove the data folder (profile, subscriptions, web password) and the user"}},
			Example: "sudo linker server uninstall",
			Run:     serverUninstall, Human: humanServerResult,
		},
		{
			Noun: "server", Verb: "status", Local: true,
			Summary: "show the Linker service on this server: running or not, web UI address, password, version",
			Run:     serverStatus, Human: humanServerStatus,
		},
		{
			Noun: "version", Summary: "print the Linker version", Local: true,
			Run: func(ctx context.Context, e *Env) (any, error) {
				return map[string]string{"version": version.Version}, nil
			},
		},
		{
			Noun: "core", Verb: "start", Summary: "start (or restart) the proxy core", DryRun: true,
			Flags: []FlagSpec{{Name: "system-proxy", Kind: KindBool, Usage: "also point the OS proxy at Linker"}},
			Run: func(ctx context.Context, e *Env) (any, error) {
				return do[api.Change](ctx, e, http.MethodPost, "/v1/core/start", api.StartRequest{SystemProxy: e.Bool("system-proxy"), DryRun: dry(e)})
			},
			Human: humanChange,
		},
		{
			Noun: "core", Verb: "stop", Summary: "stop the proxy core and restore the OS proxy if Linker set it", DryRun: true,
			Run: func(ctx context.Context, e *Env) (any, error) {
				return do[api.Change](ctx, e, http.MethodPost, "/v1/core/stop", api.StopRequest{DryRun: dry(e)})
			},
			Human: humanChange,
		},
		{
			Noun: "core", Verb: "list", Summary: "list the selectable proxy cores (sing-box, mihomo, xray, concord), which is selected and whether each can run here",
			Example: "linker core list",
			Run:     get[api.CoreList]("/v1/core"),
			Human:   humanCores,
		},
		{
			Noun: "core", Verb: "status", Summary: "show the selected proxy core and whether it is running",
			Example: "linker core status",
			Run:     get[api.CoreList]("/v1/core"),
			Human:   humanCores,
		},
		{
			Noun: "core", Verb: "switch", Summary: "switch the proxy core (sing-box, mihomo, xray or concord); a running core restarts on the new one, rolling back if it fails", DryRun: true,
			Flags:   []FlagSpec{{Name: "core", Kind: KindString, Required: true, Usage: "sing-box, mihomo, xray or concord", Enum: profile.CoreNames}},
			Example: "linker core switch --core mihomo",
			Run: func(ctx context.Context, e *Env) (any, error) {
				return do[api.Change](ctx, e, http.MethodPost, "/v1/core/switch", api.CoreSwitchRequest{Core: e.Str("core"), DryRun: dry(e)})
			},
			Human: humanChange,
		},
		{
			Noun: "core", Verb: "geo", Summary: "show mihomo geo database state; --download fetches geoip.dat and geosite.dat",
			Flags:   []FlagSpec{{Name: "download", Kind: KindBool, Usage: "start downloading the geo databases"}},
			Example: "linker core geo --download",
			Run: func(ctx context.Context, e *Env) (any, error) {
				if e.Bool("download") {
					return do[api.GeoDataStatus](ctx, e, http.MethodPost, "/v1/core/geo/download", nil)
				}
				return do[api.GeoDataStatus](ctx, e, http.MethodGet, "/v1/core/geo", nil)
			},
		},
		{
			Noun: "mode", Verb: "set", Summary: "switch outbound mode", DryRun: true,
			Flags:   []FlagSpec{{Name: "mode", Kind: KindString, Required: true, Usage: "rule, global or direct", Enum: modes}},
			Example: "linker mode set --mode global",
			Run: func(ctx context.Context, e *Env) (any, error) {
				return do[api.Change](ctx, e, http.MethodPost, "/v1/mode", api.ModeRequest{Mode: e.Str("mode"), DryRun: dry(e)})
			},
			Human: humanChange,
		},
	}
}

func updateCommands() []*Command {
	return []*Command{
		{
			Noun: "update", Verb: "check",
			Summary: "is a newer Linker released? (Linker also checks by itself every few hours)",
			Flags:   []FlagSpec{{Name: "force", Kind: KindBool, Usage: "ask GitHub now instead of using the last answer"}},
			Run: func(ctx context.Context, e *Env) (any, error) {
				path := "/v1/update"
				if e.Bool("force") {
					path += "?force=1"
				}
				return get[api.UpdateInfo](path)(ctx, e)
			},
			Human: func(w io.Writer, v any) {
				u := v.(api.UpdateInfo)
				switch {
				case u.Disabled != "":
					fmt.Fprintf(w, "Linker %s does not update itself: %s\n", u.Current, u.Disabled)
				case u.Error != "":
					fmt.Fprintf(w, "could not check: %s\n", u.Error)
				case u.Downloading && u.Progress != nil && u.Progress.Total > 0:
					fmt.Fprintf(w, "downloading Linker %s: %d%%\n", u.Latest, u.Progress.Done*100/u.Progress.Total)
				case u.Downloading:
					fmt.Fprintf(w, "downloading Linker %s\n", u.Latest)
				case u.Newer && u.Downloaded:
					fmt.Fprintf(w, "Linker %s is downloaded; `linker update install` installs it and restarts (this is %s)\n", u.Latest, u.Current)
				case u.Newer:
					fmt.Fprintf(w, "Linker %s is out (this is %s): %s\n", u.Latest, u.Current, u.URL)
					if u.DownloadError != "" {
						fmt.Fprintf(w, "the last download failed: %s\n", u.DownloadError)
					}
				default:
					fmt.Fprintf(w, "Linker %s is up to date (latest %s)\n", u.Current, u.Latest)
				}
			},
		},
		{
			Noun: "update", Verb: "dismiss", DryRun: true,
			Summary: "stop reminding of a release (the app's new-version card); a later release reminds again",
			Flags:   []FlagSpec{{Name: "version", Kind: KindString, Usage: "the release, e.g. v0.4.0 (default: the latest); \"\" stops none"}},
			Example: "linker update dismiss --version v0.4.0",
			Run: func(ctx context.Context, e *Env) (any, error) {
				v := e.Str("version")
				if !e.Has("version") {
					var u api.UpdateInfo
					if err := call(ctx, e, http.MethodGet, "/v1/update", nil, &u); err != nil {
						return nil, err
					}
					if u.Latest == "" {
						return nil, &api.Error{Code: api.CodeBadRequest, Message: "no release known yet", Suggestion: "run linker update check --force, or pass --version"}
					}
					v = u.Latest
				}
				return do[api.UpdateInfo](ctx, e, http.MethodPost, "/v1/update/dismiss", api.UpdateDismiss{Version: v, DryRun: dry(e)})
			},
		},
		{
			Noun: "update", Verb: "download",
			Summary: "download and verify the latest release without installing it (the app installs it on its next update install or restart)",
			Run: func(ctx context.Context, e *Env) (any, error) {
				return do[api.UpdateInfo](ctx, e, http.MethodPost, "/v1/update/download", struct{}{})
			},
		},
		{
			Noun: "update", Verb: "install",
			Summary: "download the latest release, verify it, and let the app install it and restart (desktop app only)",
			Run: func(ctx context.Context, e *Env) (any, error) {
				return do[api.UpdateInfo](ctx, e, http.MethodPost, "/v1/update/install", struct{}{})
			},
		},
		{
			Noun: "update", Verb: "cancel",
			Summary: "stop the update download under way (its partial file is removed)",
			Run: func(ctx context.Context, e *Env) (any, error) {
				return do[api.UpdateInfo](ctx, e, http.MethodPost, "/v1/update/cancel", struct{}{})
			},
		},
		{
			Noun: "tun", Verb: "on", DryRun: true,
			Summary: "enhanced mode on: a virtual network interface takes every app's traffic, including apps that ignore the system proxy (installs the Linker Helper first if needed)",
			Run: func(ctx context.Context, e *Env) (any, error) {
				return do[api.Change](ctx, e, http.MethodPost, "/v1/tun", api.TUNRequest{Enabled: true, DryRun: dry(e)})
			},
			Human: humanChange,
		},
		{
			Noun: "tun", Verb: "off", DryRun: true,
			Summary: "enhanced mode off: back to the system proxy only",
			Run: func(ctx context.Context, e *Env) (any, error) {
				return do[api.Change](ctx, e, http.MethodPost, "/v1/tun", api.TUNRequest{Enabled: false, DryRun: dry(e)})
			},
			Human: humanChange,
		},
	}
}

func runtimeTailCommands() []*Command {
	return []*Command{
		{
			Noun: "sysproxy", Verb: "enable", Summary: "point the OS HTTP/HTTPS/SOCKS proxy at Linker (macOS, Windows)", DryRun: true,
			Run: func(ctx context.Context, e *Env) (any, error) {
				return do[api.Change](ctx, e, http.MethodPost, "/v1/system-proxy", api.SystemProxyRequest{Enabled: true, DryRun: dry(e)})
			},
			Human: humanChange,
		},
		{
			Noun: "sysproxy", Verb: "disable", Summary: "turn the OS proxy off", DryRun: true,
			Run: func(ctx context.Context, e *Env) (any, error) {
				return do[api.Change](ctx, e, http.MethodPost, "/v1/system-proxy", api.SystemProxyRequest{Enabled: false, DryRun: dry(e)})
			},
			Human: humanChange,
		},
		{
			Noun: "schema", Summary: "describe every command, flag and exit code as JSON (--command or --noun for part of it, --brief for names and summaries only)", Local: true,
			Flags: []FlagSpec{
				{Name: "command", Kind: KindString, Usage: "only this command, e.g. \"node test\""},
				{Name: "noun", Kind: KindString, Usage: "only this noun's commands, e.g. node"},
				{Name: "brief", Kind: KindBool, Usage: "names and summaries only: a small index to pick a command from"},
			},
			Example: `linker schema --brief; linker schema --command "node test"`,
			Run:     schemaRun,
		},
	}
}
