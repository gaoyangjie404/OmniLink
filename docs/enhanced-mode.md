# Enhanced mode

Normally OmniLink sets itself as the system proxy. Apps that honour the system proxy (browsers, most desktop apps) go through it; apps that ignore it (games, many command-line tools, Docker, some chat apps) go straight out and never see OmniLink's rules.

Enhanced mode adds a virtual network interface (TUN) that takes every app's traffic. OmniLink then routes all of it with the same rules, groups and per-app choices, and names the app behind each connection.

Turn it on in the app (Home or Settings), or with the CLI and MCP:

```bash
omnilink tun on
```

```bash
omnilink tun off
```

## Windows: the app runs elevated

Windows uses a different model from macOS and Linux. The first time enhanced
mode is turned on, OmniLink asks for administrator rights once (UAC) and restarts
itself elevated; the proxy core then creates the TUN interface in that same
elevated app process. There is no OmniLink Helper service. This is the same model
as v2rayN or Clash Verge Rev without service mode.

- An administrator account is needed for that one UAC prompt; a standard
  account cannot use enhanced mode.
- While enhanced mode is on, the **whole app** runs elevated, not only the
  core: the UI, the profile and the agent API are in the same administrator
  process. That isolates less than the macOS/Linux Helper. Quit OmniLink when
  enhanced mode is not needed if that matters.
- Turning enhanced mode off keeps the elevated process until the next start;
  the next normal launch is not elevated.
- Started at login with enhanced mode saved on, OmniLink starts in normal mode
  and Home/tray offer **Restart as administrator**; it never prompts for UAC at
  login by itself. Dismissing UAC leaves everything as it was.
- DNS follows the TUN interface (`auto_route` + `strict_route`), as on other
  platforms. Quitting, killing the process or a crash removes the interface
  and restores the system DNS. A killed process can leave the system proxy
  pointing at OmniLink's stopped port; the next start repairs that before
  anything else.
- OmniLink Preview has its own data directory and API port; use it to test this.
  The SYSTEM-service Helper design for Windows is paused; see
  [windows-enhanced-mode.md](windows-enhanced-mode.md).

## The OmniLink Helper (macOS and Linux)

On macOS and Linux, creating a network interface needs administrator rights while OmniLink itself runs as you. A small service, the OmniLink Helper, runs the proxy core as root, and OmniLink drives it over a local socket. Everything else (profile, rules, the app, the API) stays in your user account.

The first time you turn enhanced mode on, the app installs the helper; macOS asks for your administrator password once. Installing again replaces it. On macOS the helper is a launchd service:

| | |
|---|---|
| Binary | `/Library/PrivilegedHelperTools/dev.omnilink.helper` (root-owned, so other programs cannot replace it) |
| Service | `/Library/LaunchDaemons/dev.omnilink.helper.plist` (starts at boot, restarts if it exits) |
| Socket | `/var/run/dev.omnilink.helper.sock` |
| Folder and log | `/Library/Application Support/dev.omnilink.helper/` |

The preview app and its bundled `omnilink-preview` CLI use `dev.omnilink.helper.preview` instead, with a separate `omnilink-preview` data directory and API port 9098. Explicit `--home`, `LINKER_HOME`, and daemon/helper flags still override these defaults for isolated tests. A renamed symlink to an official CLI is not a preview build.

### The Helper in the app bundle (macOS 13 and later)

On macOS 13 and later, turning enhanced mode on registers the OmniLink
Helper that comes inside the app (SMAppService) instead of installing one
with the administrator password:

1. The first time, macOS asks you to allow it: the app opens **System
   Settings › General › Login Items & Extensions**, where you switch on
   OmniLink (under "Allow in the Background"). Settings › Enhanced mode says
   the Helper waits for approval and has an **Open System Settings** button;
   `omnilink status` says `helper_registration: requires_approval`, and
   `omnilink helper approve` opens the page. Then turn enhanced mode on again.
2. From then on launchd runs the Helper from the app. Updating OmniLink
   updates it: when the new version's Helper differs (see below), the app
   asks the running Helper to restart into the new build, with no password,
   and connects again by itself.
3. If macOS will not register it (the app is not signed with a Developer
   ID, as in a local build, or the plist is missing), or on macOS 12, the
   app installs the Helper with the administrator password as before; the
   app's log says why.

To remove it, switch OmniLink off in System Settings › General › Login Items
& Extensions, or move the app to the Trash. A Helper installed the old way
is removed with `sudo omnilink helper uninstall`.

How it works: the app also carries its Helper: `Contents/Library/LaunchDaemons/<label>.daemon.plist`
runs the bundled `omnilink` CLI as `helper run --label <label> --managed`
(`dev.omnilink.helper.daemon`; the preview's is `dev.omnilink.helper.preview.daemon`,
so the two never meet). Registered with SMAppService, it is approved once in
System Settings › General › Login Items & Extensions, and from then on it is
the Helper in the app: replacing the app replaces it, without the
administrator password. The plist is the same for every user, so this Helper
finds its owner (the only user it serves) itself:

- a Helper installed the old way names its owner (`--owner-uid` in
  `/Library/LaunchDaemons/<label>.plist`): that owner is kept;
- otherwise the owner kept in its folder (`owner`, root's);
- otherwise, on its very first start, the user logged in at the screen. The
  helper log says which uid it took. `sudo omnilink helper set-owner` gives it
  to another user (it restarts).

On its first start it also replaces a Helper installed the old way: it stops
that service (which puts DNS and forwarding back as it stops), removes its
plist and binary, and keeps the folder with its recovery records, which it
finishes itself. Its owner can ask it to restart into the build now in the
app (after an update), at most once a minute. The socket, the folder and the
checks on what it runs are the same as before.

#### Checking on a real Mac

With the OmniLink Preview from the **Signed Mac preview** workflow (Developer
ID signed and notarized; a local `make preview-app` is signed ad hoc, which
macOS may refuse to register):

1. **First approval.** A Mac with no OmniLink Helper: turn enhanced mode on.
   System Settings opens at Login Items & Extensions; Settings › Enhanced
   mode says it waits for approval. Allow OmniLink, turn enhanced mode on
   again: it works, without a password prompt. `sudo launchctl print
   system/dev.omnilink.helper.preview.daemon` shows it running from the app;
   `/Library/Application Support/dev.omnilink.helper.preview/helper.log` says
   which uid claimed it, and `owner` holds that uid.
2. **Update without a password.** Replace the app with a build whose
   Helper revision differs, connected in enhanced mode. Home shows Update
   now; press it: no password, the Helper restarts (its log says so) and
   OmniLink connects again. A second press within a minute is refused.
3. **Migration from the old Helper.** On a Mac with a Helper installed the
   old way (`/Library/LaunchDaemons/dev.omnilink.helper.preview.plist`), with
   enhanced mode on: update and approve as in 1. The old plist and
   `/Library/PrivilegedHelperTools/dev.omnilink.helper.preview` are gone, the
   folder stays, the owner is the old `--owner-uid`, DNS settings are
   normal after stopping, and `dns-backup.json`/`forwarding-backup.json`
   are not left behind.
4. **Preview beside the official app.** Both installed, each with its own
   Helper (`dev.omnilink.helper.daemon`, `dev.omnilink.helper.preview.daemon`):
   approving or updating one does not touch the other.
5. **Declined.** Switch OmniLink off in Login Items & Extensions: enhanced
   mode says it waits for approval again; nothing else changes.
6. **Removal.** Move the Preview app to the Trash: its Helper stops;
   enhanced mode in the official app keeps working.
7. **macOS 12** (if available): the password install, as before.

### When the Helper needs an update

A OmniLink update does not always need a new Helper. The Helper carries a
revision: a fingerprint of the code that runs in it (the Helper, the
embedded proxy core and sing-box, the packages they use, and the Go
release they are built with). The app
compares that revision, not its version number, so a release that changes
only the app, the web UI or the docs keeps the installed Helper, and asks
for no password. When the code that runs in the Helper changed, `omnilink
status` says `helper: outdated`, Home shows **Update now**, and the tray
menu shows **Update OmniLink Helper**. A Helper from before revisions is
always outdated once.

Updating replaces the Helper process, which stops the core running in it.
OmniLink connects again in the new Helper by itself when it was connected
before (in enhanced or normal mode); when it was off, it stays off. If it
cannot connect again, it says so (a notification, and the error in
`omnilink event list`); press Connect on Home.

For developers: `internal/helperrev/revision.txt` is the revision. After
changing code that runs in the Helper, run `make helper-revision` and
commit the file; a test (`internal/helperrev/revgen`) fails while it is
stale.

From a terminal:

```bash
sudo omnilink helper install
```

```bash
omnilink helper status
```

```bash
sudo omnilink helper uninstall
```

### Linux

On Linux with systemd the helper is a system service, installed the same way (`sudo omnilink helper install`, or by OmniLink itself in a desktop session: polkit asks for your password once):

| | |
|---|---|
| Binary | `/usr/local/lib/dev.omnilink.helper/omnilink` (root-owned) |
| Service | `/etc/systemd/system/dev.omnilink.helper.service` (starts at boot, restarts if it exits; the owner's home is read-only to it) |
| Socket | `/run/dev.omnilink.helper.sock` |
| Folder | `/var/lib/dev.omnilink.helper/`; the log is in the journal: `journalctl -u dev.omnilink.helper` |

Without systemd (or to try it out), run it as root yourself: `sudo omnilink helper run` (with `sudo`, `--owner-uid` defaults to your user). It runs in the foreground until stopped.

Where OmniLink cannot install the helper itself (the CLI daemon on macOS; Linux without systemd, or without polkit in a desktop session), Settings says so up front and shows the command to run (`sudo omnilink helper install`, or `sudo omnilink helper run` on Linux without systemd, with `--label` for a non-default helper); the switch turns on once the helper answers. `GET /v1/status` reports the same in `helper_setup`.

#### DNS on Linux: nothing to change, nothing to restore

On Linux the helper does not touch the system's DNS settings (`/etc/resolv.conf`, NetworkManager, systemd-resolved's global settings):

- With **systemd-resolved** (Ubuntu, Fedora and most current desktops), the core sets DNS on its own interface only (`resolvectl dns`/`domain ~.` for that link), so resolved sends every query there. That setting belongs to the interface: when enhanced mode stops, or the helper is killed and the interface disappears, it goes with it.
- **Without systemd-resolved**, whatever resolver `/etc/resolv.conf` names (a public server, the router, or a local forwarder such as dnsmasq or unbound on `127.0.0.1`) sends its queries out over the network, and every outgoing packet now goes through the interface, where the core answers DNS.

Either way there is no saved state that a crash could leave behind, unlike macOS, whose resolver bypasses the virtual interface and so has to be pointed at OmniLink.

The routing rules enhanced mode adds (`ip rule`) are in a range of the helper's own (table `24000`+ and priorities `20000`+, different for the preview helper, away from sing-box's defaults that other tools use). The core removes them when it stops; if the helper is killed before that, they are harmless (their table is empty once the interface is gone) and the helper removes exactly those when it starts again. `scripts/tun-e2e` tests both, including a `kill -9`.

### What the helper accepts

The helper runs as root, so it trusts nothing it is sent:

- **Who may connect.** The socket belongs to the user who installed the helper (mode `0600`), and each connection's peer is checked by the kernel (`LOCAL_PEERCRED` on macOS, `SO_PEERCRED` on Linux): only that user and root are served.
- **What it runs.** Every config is filtered before the core sees it. Logs never go to a file. The cache file lives in the helper's own folder. The controller listens on loopback only. The checked file inputs (local rule sets and `*_path` fields such as certificates and keys) are restricted to the installed user's home, as described below.

On macOS and Linux, file inputs checked by the helper (local rule sets and
`*_path` fields, including arrays) must be existing regular files owned by the
installed user, with owner-read permission. Symlinks below home, hard links,
missing files and special files are rejected. A symlinked home itself is
resolved before anchoring the home directory.

The helper opens each component with `openat` and `O_NOFOLLOW`, then copies
from that file handle into a helper-owned 0700 directory with 0600 files. The
core receives only those private copies, retained until it stops or is
replaced. Editing an original certificate or local rule set requires applying
the configuration again. Each preparation permits at most 64 unique files,
32 MiB per file and 128 MiB total. Temporary Check inputs and failed reloads
are removed; a crash may leave private `config-inputs-*` directories for
administrator cleanup after the helper has stopped. Other sing-box filesystem
features require a separate policy review; these checks are not a general
filesystem sandbox. Windows core activation remains disabled.

## How it behaves

- The interface gets `172.19.0.1/30` and `fdfe:dcba:9876::1/126` (IPv4 only where the system has no IPv6), with automatic and strict routes, so traffic cannot slip around it.
- OmniLink's own outgoing connections are bound to the real network interface, so they do not loop back in.
- DNS queries are answered by OmniLink's DNS settings. macOS's resolver sends its queries out of the real network interface, never into the virtual one, so on macOS the core also answers DNS on `127.0.0.1:53`, and while enhanced mode runs the helper points every network service's DNS server there (and flushes the DNS cache, so answers cached before, poisoned ones on a censored network, are not reused). The previous DNS settings are saved in the helper's folder. The updated helper restores them only while the current value still matches OmniLink's installed value, verifies the result, preserves external changes and keeps failed recovery records for retry. See [network audit](network-audit.md). A "system" DNS server in your DNS settings means the network's own server (DHCP) in enhanced mode, since the system's resolver now points at OmniLink.
- **Fake IP** (on by default; `fake_ip: false` in the profile turns it off): apps' DNS queries are answered with addresses from `198.18.0.0/15` (and `fc00::/18` where the system has IPv6), which OmniLink maps back to the names. A line then receives the name, not an address, and resolves it at its end, so poisoned answers no longer matter and apps do not wait for a real lookup. Names in `dns.hosts` get their mapped addresses and names in `dns.policy` their server's real answer (see [DNS](profile.md#dns)); names that rules send direct, and local names (`.lan`, `.local`, `.localdomain`, `.home.arpa`, Tailscale's `.ts.net`), still get real addresses. `omnilink dns query --name <domain>` shows which applies and what an app gets. Fake answers live 30 seconds, and the mappings are kept across reloads (in the helper's cache file), so apps holding one keep working while OmniLink reloads and stale ones are gone soon after enhanced mode stops.
- Updating OmniLink from inside the app keeps the proxy working when the OmniLink Helper is installed: the core moves into the helper (or is already there), keeps running while OmniLink is replaced, and the new OmniLink takes it over. Without the helper the proxy pauses for the few seconds OmniLink is away.
- Turning it off is quick: the core stays in the OmniLink Helper, without the virtual interface, and serves the proxy port as before. It moves back inside OmniLink the next time the core starts (OmniLink restarts, or `omnilink core stop` and `start`). Moving it at once would mean waiting about 30 seconds: macOS keeps a port that root's closed connections used from another user until they expire.
- If the core cannot start in the helper, OmniLink goes back to normal mode instead of leaving the computer offline, and says why (`omnilink event list`).
- Turning it off works even when the profile no longer builds (a hand edit, a rule set gone): the setting is saved, and the core, which cannot be reloaded without it, stops (system proxy off, DNS put back); fix the profile (`omnilink profile check`), then start OmniLink again. The same holds for turning IPv6 and LAN access off.
- The system proxy setting is independent: with both on, browsers use the proxy port and everything else goes through the interface.

See [Tunnel and route audit](network-audit.md) for read-only inspection, planned changes, optional Tailscale bypass, recovery records and verification limits.
