<div align="center">
  <img src="cmd/linker-app/build/icon-256.png" width="112" alt="OmniLink app icon" />
  <h1>OmniLink</h1>
  <p><strong>Your network, with clear control.</strong></p>
  <p>A proxy client for people and agents. Desktop app · CLI · Local API · MCP</p>
  <p><strong>English</strong> · <a href="README.zh-CN.md">简体中文</a> · <a href="README.zh-TW.md">繁體中文</a></p>
  <p>
    <a href="https://github.com/gaoyangjie404/OmniLink/releases/latest"><img src="https://img.shields.io/github/v/release/gaoyangjie404/OmniLink?style=flat-square&color=7891ad" alt="Latest release" /></a>
    <a href="https://github.com/gaoyangjie404/OmniLink/actions/workflows/ci.yml"><img src="https://github.com/gaoyangjie404/OmniLink/actions/workflows/ci.yml/badge.svg" alt="CI" /></a>
    <a href="LICENSE"><img src="https://img.shields.io/badge/license-GPL--3.0--or--later-7891ad?style=flat-square" alt="License: GPL-3.0-or-later" /></a>
    <a href="https://linux.do"><img src="https://img.shields.io/badge/LINUX-DO-ffb003?style=flat-square&labelColor=3f3f46" alt="LINUX DO" /></a>
  </p>
  <p><a href="https://github.com/gaoyangjie404/OmniLink/releases/latest">Download</a> · <a href="#quick-start">Quick start</a> · <a href="docs/agent-setup.md">Connect your agent</a> · <a href="#documentation">Documentation</a></p>
</div>

---

<p align="center">
  <img src="docs/assets/linker-home-en.png" width="1000" alt="OmniLink desktop home showing live traffic, the selected route, network health and app connections." />
  <br />
  <sub>OmniLink home · demo data</sub>
</p>

OmniLink brings desktop controls and agent automation to the same proxy engine. See where traffic goes, choose routes for apps and sites, and inspect the result through a readable YAML profile, a JSON CLI or a local API. It is built on the [sing-box](https://sing-box.sagernet.org/) core, in the spirit of Surge.

**Desktop:** macOS, Windows and Linux, in English, Simplified Chinese or Traditional Chinese (following the system, or chosen in Settings). **Command line:** macOS, Windows and Linux. The features below describe `main`; check the [release notes](CHANGELOG.md) for what ships in each version.

## Why OmniLink

| | What you can do |
| --- | --- |
| **See your network** | View live traffic and app connections, check network health, explain which rule and node a request uses, and read the core's and OmniLink's log (secrets masked) on the Logs page. |
| **Choose how traffic travels** | Route apps and sites through a specific node, a country, the fastest line, DIRECT or REJECT. Use Rule, Global or Direct mode. |
| **Use measured results** | Identify a node's actual exit country and city; choose automatic routes by real download speed rather than latency alone. |
| **Extra proxy ports** | Open more local ports ([listeners](docs/profile.md#listeners-and-sub-rules)), each with its own sub-rule table or line, for example one port per project or device. |
| **Gateway for LAN devices** | Phones, TVs and game consoles that set this computer as their gateway and DNS go through OmniLink, all their TCP and UDP ([gateway mode](docs/lan-devices.md#gateway-mode); enhanced mode, trusted networks only). |
| **Bring your own configuration** | Import share links, subscriptions and Clash/mihomo configurations. Manage rule subscriptions and readable YAML profiles. |
| **Let an agent help** | Use the same engine through the CLI, local HTTP API, MCP server and installable skill, with structured output and dry-run support. |
| **Separate browser profiles** | An optional Dia/Chromium extension pins an independent profile to a node and checks a website before opening it. |

**Protocols:** VLESS (REALITY / Vision), VMess, Shadowsocks (including 2022 and supported plugins), Trojan, Hysteria2, TUIC, SOCKS5 and HTTP(S). Transports include WebSocket, gRPC, HTTP/2 and HTTPUpgrade, with uTLS fingerprints. See the [profile reference](docs/profile.md) for configuration details and limitations.

## Dual cores and OmniLink additions

OmniLink embeds **two proxy cores in one app**: sing-box and mihomo. Switch between them in **Settings → Proxy core**; switching restarts the core and automatically rolls back to the previous core if the new one fails to start. No separate mihomo binary is needed.

- **Geo databases** — when mihomo rules use GEOIP/GEOSITE, OmniLink offers a one-click download (banner on switching, plus a permanent row in Settings) with progress and retry.
- **Home controls** — start/stop buttons on the home page disconnect without quitting the app; the UI follows a Material style inspired by FlClash, with latency colour coding and page-level scrolling.
- **Merge / Script overrides** — global and per-subscription YAML Merge and JavaScript Script overrides (design referenced from Clash Verge Rev), applied to both cores; a failing script falls back to the original configuration.
- **Rules** — rule list search/filter, custom rules that take priority over subscription rules, and rule-set references, effective on both cores.

### Three cores, refreshed home and in-app updates

On top of the two embedded cores above, OmniLink now offers a **third core, Xray**, plus a refreshed interface:

- **Xray core (external engine)** — Xray is not linked into the OmniLink executable. It runs as a separate, pinned upstream engine (`xray-engine.exe` beside the app on Windows, or the companion installed next to the app/CLI; see [Xray core](docs/xray-core.md)). It supports VLESS (Vision / REALITY / XHTTP), VMess, Shadowsocks, Trojan and SOCKS/HTTP outbounds. Switching to it in **Settings → Proxy core** rolls back automatically if it fails to start, and Settings shows why it is unavailable when the engine is missing.
- **Xray enhanced mode** — experimental TUN support exists on **Linux only** (protected, administrator-provisioned; see [docs/xray-core.md](docs/xray-core.md)). On **Windows (and macOS) Xray has no enhanced mode**; use sing-box or mihomo for TUN there.
- **Concord core (experimental, external engine)** — a fourth, trial core: [Concord](https://github.com/concord-net/concord) v0.1.0+3, pinned and SHA-256-verified, running as `concord-engine.exe` beside the app (keep it, `xray-engine.exe` and `resources/` next to `OmniLink.exe`; do not move the app alone). It reads the same Clash YAML as mihomo — with native smart groups — in **system proxy mode only** (no enhanced mode/TUN yet). Nodes it does not support are skipped with a warning naming them; a switch that would empty a group rolls back. The upstream binary is unsigned, so SmartScreen/antivirus may warn on first run. See [Concord core](docs/concord-core.md).
- **iOS-style home with a floating glass dock** — the home page leads with a large connection card, current-line and live-traffic cards, and a floating translucent glass navigation dock (Home · Nodes · Subscriptions · Settings · More). Clicking the OmniLink brand returns home; clicking a fastest line switches to it.
- **Core info card** — the home page shows the running core and version, system-proxy address, mixed proxy port, uptime and rule count, next to a compact network-health card with the active-connection count. The current-line card also shows the exit IP's provider and location.
- **MiSans typeface** — the interface uses the rounded MiSans font (subset bundled with the app), with Simplified-Chinese-first fallbacks.
- **One-click in-app update** — when a newer release exists, **Settings → Version & updates** offers “Update to vX”: OmniLink downloads it in-app with progress, verifies it against the release `SHA256SUMS`, replaces the executable and restarts automatically, rolling back on failure. Update checks point at **this repository** ([gaoyangjie404/OmniLink](https://github.com/gaoyangjie404/OmniLink/releases/latest)); release assets are named `OmniLink_<version>_windows_amd64.exe` plus `SHA256SUMS`.
- **Command palette and wide sidebar** — press **Cmd/Ctrl+K** to search pages and actions (mode changes, latency tests, system proxy and enhanced-mode toggles). Windows 1,100 px and wider can show an optional left sidebar instead of the dock. Dialogs close with Esc and trap focus; Requests, Logs and Locations keep their filters when switching pages.

## Download

Get packages and `SHA256SUMS` from **[the latest release](https://github.com/gaoyangjie404/OmniLink/releases/latest)**.

| Platform | Package | Getting started |
| --- | --- | --- |
| **macOS · Apple silicon & Intel** | `OmniLink_<version>_macos.dmg` | Open the disk image and drag OmniLink to Applications. Universal and per-chip ZIPs are also available. |
| **Windows · x64** | `OmniLink_<version>_windows_amd64.exe` | Run the desktop app. It requires Microsoft WebView2. |
| **Windows · ARM64** | `OmniLink_<version>_windows_arm64.exe` | Use this build on ARM Windows devices; WebView2 is required. |
| **Linux · x64 / ARM64 (Debian, Ubuntu)** | `OmniLink_<version>_linux_<arch>.deb` | `sudo apt install ./OmniLink_<version>_linux_<arch>.deb`. Includes the `omnilink` CLI; updates come as new packages. |
| **Linux · x64 / ARM64 (Fedora)** | `OmniLink_<version>_linux_<arch>.rpm` | `sudo dnf install ./OmniLink_<version>_linux_<arch>.rpm`. Includes the `omnilink` CLI; updates come as new packages. Enhanced mode is not yet verified on Fedora (see below). |
| **Linux · x64 / ARM64 (any distribution)** | `OmniLink_<version>_linux_<arch>.AppImage` | `chmod +x` it and run it; it updates itself. Use the CLI archive for `omnilink` on your `PATH`. |
| **OpenWrt routers · arm64 / armv7 / x86-64** | `omnilink_<version>_openwrt_<arch>.ipk` | `opkg install` it on the router: it proxies the whole LAN. See [OmniLink on OpenWrt](docs/openwrt.md). |
| **Android · phones and tablets (8.0 or newer)** | `OmniLink_<version>_android_arm64-v8a.apk` | Download it on the phone and open it to install (allow installs from your browser or file manager when asked). `_android_universal.apk` runs on any device. OmniLink runs as a VPN; newer APKs install over older ones and keep your lines. See [OmniLink for Android](android/README.md). |
| **Linux server (no desktop) · x64 / ARM64** | `omnilink_<version>_linux_<arch>.tar.gz` | `sudo ./omnilink-linux-<arch> server install`: a systemd service you manage from a browser. See [OmniLink on a Linux server](docs/linux-server.md). |
| **CLI · macOS / Windows / Linux** | `omnilink_<version>_<os>_<arch>` archives | Extract the binary and put it on your `PATH`. |

The Linux app needs GTK 4 and WebKitGTK 6.0: Ubuntu 24.04, Debian 13, Fedora 39 or newer (`apt install libwebkitgtk-6.0-4`, `dnf install webkitgtk6.0`; the .deb and .rpm pull them in). On older systems, such as Ubuntu 22.04, use the CLI with `omnilink daemon run`; enhanced mode works there too. On Fedora the app and the system proxy are tested (the `.rpm` is installed and started in Fedora on every release), but enhanced mode is not yet verified with SELinux enforcing: if the OmniLink Helper does not start, `journalctl -u dev.omnilink.helper` and `sudo ausearch -m avc -ts recent` say why. Removing the `.deb` or `.rpm` also removes the OmniLink Helper service; upgrading keeps it. The system proxy is set on GNOME-family desktops and KDE Plasma; the tray icon shows where the desktop supports tray icons (KDE, Xfce, Cinnamon, Ubuntu's GNOME; plain GNOME needs the AppIndicator extension), and without one, closing the window quits OmniLink.

Some release builds use ad-hoc signing on macOS or are unsigned on Windows. Check the release details, verify the package checksum and review your operating system's security prompts before installing. OmniLink supplies the client software; you provide your own authorized nodes or subscriptions.

### Optional Xray core

OmniLink can switch between sing-box, Mihomo, and [Xray](docs/xray-core.md).
The Windows Core Preview includes Xray as a separate ordinary-user engine.
For other desktop builds, install the pinned companion beside the app or
CLI, then choose Xray in Settings. Xray supports normal proxy mode only;
Enhanced Mode stays available with the other cores. An unsuccessful live
core switch restores the previous core and profile.

### Desktop keyboard shortcuts

Press **Cmd/Ctrl+K** to find a page or action. The palette supports mode changes, latency tests, the system proxy (when supported), and Enhanced Mode. Wide windows (1,100 px and up) can show an optional navigation sidebar. The Requests, Logs and Locations filters are retained when switching pages.

## Quick start

1. Open OmniLink. On first run a three-step guide walks you through it: import lines (migrating from Surge / Clash first when one is found, or a subscription or share link), check the line OmniLink picked with a speed test, then turn on the system proxy or enhanced mode with a connection check. Skip it at any time; **Settings → Getting started guide** opens it again.
2. To do it by hand: import a node link or subscription, choose a line, then enable the system proxy. Use **Rule** mode for per-app and per-site routing.
3. Open Apps or Sites to choose how individual apps and sites connect. Check live connections or network diagnostics to verify the result.

On macOS, opening the app also links its bundled CLI into `~/.local/bin`. Keep the app running for the commands below; add that directory to `PATH` if needed. On other platforms, use the CLI archive. Without the desktop app, start the service with `omnilink daemon run` in a separate terminal.

```bash
omnilink status
omnilink node list
omnilink node test --group Proxy
omnilink route explain --host api.openai.com --process Cursor
omnilink conn list
```

To import and select your own line from the terminal:

```bash
# Replace the placeholders with your own authorized subscription and node name.
omnilink sub add --name my-subscription --url "https://your-subscription-url" --group Proxy
omnilink core start --system-proxy
omnilink group select --group Proxy --member "YOUR_NODE_NAME"
```

Keep subscription URLs, node credentials and API tokens private.

<details>
<summary><strong>Data directories and network modes</strong></summary>

| Platform | Default data directory |
| --- | --- |
| macOS | `~/Library/Application Support/omnilink` |
| Windows | `%AppData%\omnilink` |
| Linux | `~/.config/omnilink` |

Set `LINKER_HOME` or pass `--home` to use a different directory. The desktop app runs the daemon in-process; closing its window leaves it running. Quit from the menu bar or tray when you intend to stop it. Opened at login, it starts silently in the menu bar or tray (Settings, **Start silently at login**). **Free the window when closed** (Settings) makes closing the window give back the memory its page uses, about 300 MB, leaving only the tray icon and the proxy; the window is built again when you open it. The menu-bar (tray) menu also switches the mode, the system proxy, enhanced mode and the main groups' lines (with their latency), shows the speed, and copies a terminal proxy command. Its **Apps & Sites** submenu changes the line of each app, kind of site, site or rule list that has one of its own (set on the Apps and Sites pages), with the same choices as those pages: up to ten rows, apps used in the last ten minutes first, then **More…** to open the page. On macOS it starts with **Current App**, the app in front (one OmniLink has seen use the network), even when that app has no line of its own; macOS tells OmniLink which app is in front without asking for any permission. On Windows, right-clicking OmniLink's taskbar icon (or its pinned icon) shows a jump list with the same everyday commands: Rule, Global and Direct mode, Open OmniLink and Quit OmniLink; see [Windows jump list](docs/windows-build.md#taskbar-jump-list).

The system proxy covers apps that honor it (on Linux, OmniLink sets it on GNOME-family desktops and KDE Plasma; elsewhere set it by hand or use enhanced mode). The [macOS enhanced mode on main](docs/enhanced-mode.md) uses a virtual network interface (TUN) to route traffic from apps that ignore the system proxy; it installs a privileged helper and requires administrator approval. This is separate from the browser extension's profile routing.

Global shortcuts are optional and unbound by default. Set or clear them in **Settings › Global shortcuts**; see [shortcuts and platform support](docs/hotkeys.md).

**Home** shows the line in use with its exit IP, the address its traffic leaves from (from the exit location check). The eye button next to it masks the address for screenshots. The choice is kept on this computer, or in this browser for the LAN web UI, until you press the button again. Under the traffic chart, small chips show the settings that change how traffic flows: system proxy, enhanced mode, DNS server, IPv6 and LAN access. Clicking one opens the row that changes it (Settings, or Diagnostics for the system proxy) and briefly highlights that row.

The desktop app looks for new releases every few hours. **Settings › Version & updates** shows what changed, downloads the release, verifies it against the release checksums (and, on macOS, that Apple notarized it) and restarts into it. Preview builds do not update themselves.

</details>

## For agents

Give your agent this prompt:

> Read https://raw.githubusercontent.com/chenhg5/linker/main/docs/agent-setup.md and follow the steps to connect to OmniLink. Run `omnilink status`, then tell me what you can help with.

Or connect directly:

```bash
omnilink skill install
claude mcp add omnilink -- omnilink mcp
```

Other MCP clients can run `omnilink mcp` as a stdio server. The [agent setup guide](docs/agent-setup.md) explains CLI discovery, skill installation and connection checks.

| Interface | Entry point |
| --- | --- |
| **Discover commands** | `omnilink schema` lists commands, flags and exit codes as JSON (`--brief` for an index, `--command "node test"` for one); `omnilink <noun> --help` lists a noun's verbs. |
| **Explain routing** | `omnilink route explain --host example.com` shows the matching rule and route. |
| **Share nodes** | `omnilink node share --name "HK 01"` prints a share link; `omnilink node export --format clash\|singbox\|links` exports nodes. Secrets are placeholders unless `--secrets`. |
| **Explain DNS** | `omnilink dns query --name example.com` shows which DNS server answers, what it answers and whether it is a fake IP. |
| **Edit rules** | `omnilink rule check --rule ...` validates a rule without saving it; `omnilink rule set --index N --rule ...` edits one in place; `omnilink rule types` lists types and policies. |
| **Inspect traffic** | `omnilink traffic show`, `omnilink conn list`, `omnilink request list` (history of recent connections; `--q 'github -chrome'` searches with every word, `-word` excludes, `--collapse` folds repeats into one row with ×N; the Requests page does the same and can be paused), `omnilink stats show` (data used per day and month, by app and line), `omnilink network show` (the network you are on and its policy) `omnilink event list`, and `omnilink log list` / `omnilink log tail` (the proxy core's and OmniLink's log, secrets masked). `omnilink diag export` saves a report for support with no secrets in it; `--profile 15` adds where OmniLink spends its time (for high CPU use or a hang). |
| **Check exits** | `omnilink node locate` measures exit country and city. |
| **Check services** | `omnilink node unlock --node "JP 01"` asks Netflix, Disney+, YouTube Premium, ChatGPT, Claude and Gemini through a line whether they work there, and in which region; see [Service checks](docs/service-checks.md). |
| **Preview changes** | State-changing commands support `--dry-run`; profile edits support revision checks. |
| **Local API** | See the [HTTP API reference](docs/api.md). Keep its credentials local. |

CLI output is JSON when stdout is not a terminal. Errors include a code, message, suggestion and retryability. Read current state before changing routes; do not expose subscriptions or credentials in agent logs.

## Browser Profile Launcher

The optional **[Dia / Chromium extension](browser-extension/README.md)** is a macOS prototype with its own local native bridge. It reuses OmniLink's existing CLI and authenticated browser entry; OmniLink does not need extension-specific business logic.

- Pin all proxied web traffic in one independent browser profile to one exact node, including manually opened sites.
- Search lines by name, country, city or subscription, with local favorites and recent choices.
- Open saved websites only after live route, exit and connection-quality checks pass.
- Optionally guard launcher-created tabs and attributable children, blocking new requests and closing those tabs on detected failures.
- Let local agents configure an explicitly opted-in profile through `omnilink-launcher guide` and its [Agent API instructions](browser-extension/docs/AGENT.md).

This is **best-effort session guarding, not a zero-leak firewall**. Manually opened tabs are not automatically guarded, and restored tabs after a full browser restart must be reopened through the launcher. See the extension documentation for detection delays, protocol coverage and other limits.

## Documentation

| Guide | Contents |
| --- | --- |
| [Agent setup](docs/agent-setup.md) | Connect a local agent to OmniLink. |
| [Profile reference](docs/profile.md) | Nodes, groups, routing rules and imports. |
| [Service checks](docs/service-checks.md) | Which lines work with Netflix, ChatGPT and other services, and in which region. |
| [Modules](docs/modules.md) | Rule sets you turn on and off as a whole, including Surge `.sgmodule` files. |
| [HTTP API](docs/api.md) | Local automation contract. |
| [Enhanced mode](docs/enhanced-mode.md) | TUN, the privileged helper and its boundaries. |
| [Xray core](docs/xray-core.md) | The optional external Xray engine, its limits and experimental Linux TUN. |
| [Concord core](docs/concord-core.md) | The experimental external Concord engine, system-proxy-only trial limits and skipped-node warnings. |
| [omnilink:// links](docs/links.md) | Switch modes, choose lines and open pages from Shortcuts, AppleScript, Raycast, Alfred or a script. |
| [Tunnel and route audit (macOS)](docs/network-audit.md) | Read-only routing/DNS observations, change records and recovery limits. |
| [Appearance](docs/appearance.md) | Light and dark, the accent colours, their contrast, and where the choice is kept. |
| [Terminology](docs/terminology.md) | The words the app uses, in English, Simplified and Traditional Chinese. |
| [Browser extension](browser-extension/README.md) | Install, configure and test the launcher. |
| [Architecture](docs/research-architecture.md) | Design and engineering background. |
| [Changelog](CHANGELOG.md) | Release contents and compatibility notes. |

<details>
<summary><strong>Build, develop and publish</strong></summary>

Go 1.26+ is required for the CLI. Desktop builds also need the platform's native build tools; on macOS, install Xcode command line tools; on Linux, `apt install libgtk-4-dev libwebkitgtk-6.0-dev` (then `make linux-app`, and `make linux-package` for the .deb, and the .rpm when `rpmbuild` is installed: `apt install rpm`).

```bash
make build        # bin/omnilink, with the required sing-box feature tags
make vet
make test         # Go race tests
make preview-app  # isolated OmniLink Preview on macOS
make web          # rebuild embedded UI (required after web/src changes)
make windows-app  # Windows amd64 GUI (windowsgui subsystem, no console window)
```

`make app` builds `bin/OmniLink.app`. For development, prefer `make preview-app`: it has its own bundle ID, data directory, API port 9098, CLI `omnilink-preview` and login item. It can run beside the official app without replacing it or touching its profile.

For UI development, run `cd web && npm install`, start `omnilink daemon run` with an isolated `LINKER_HOME`, then use `LINKER_TOKEN=<token from daemon.json> npm run dev`. `make web` rebuilds the embedded UI. Never commit daemon tokens or real profiles.

Release tags trigger [the release workflow](.github/workflows/release.yml). Add release notes to `CHANGELOG.md` before tagging. [The Mac packaging script](scripts/mac-package.sh) creates the packages; Developer ID signing and notarization depend on the configured release secrets. See the workflow for the current signing setup. After publishing, the workflow downloads the packages on Linux, Windows and macOS and checks them ([scripts/verify-release.sh](scripts/verify-release.sh): checksums, versions, `.deb`, `.rpm` and AppImage contents, the `.rpm` installed in a Fedora container, Mac notarization), and its summary lists how long each job waited and ran ([scripts/release-jobs-report.sh](scripts/release-jobs-report.sh): a Mac job that never got a runner says so). When GitHub's macOS machines are busy, a hand-started run can set `mac_runner` to `self-hosted` to build and check the Mac app on a maintainer's Mac registered as a self-hosted runner with the label `omnilink-release` (only this workflow uses that label; the job removes its temporary keychain afterwards). To check an existing release again, run the workflow by hand with `verify_only`; both scripts also run locally (`scripts/verify-release.sh vX.Y.Z`, `scripts/release-jobs-report.sh <run id>`).

</details>

## Responsible use & risk notice

- **Lawful, authorized use only.** Use OmniLink only for legitimate network access, development and administration. Comply with applicable laws, network policies and service terms. Do not use it for illegal activities, unauthorized access, fraud, infringement or other abuse.
- **Understand the trust boundary.** OmniLink does not supply proxy services or endorse third-party providers. You choose the nodes, subscriptions and rules you use; their operators may observe traffic metadata or unencrypted content.
- **No absolute protection.** A proxy does not guarantee anonymity, privacy, security or access to any service. Routing mistakes, outages, DNS behavior and browser/OS limitations can affect the outcome. Enhanced mode changes system networking; the browser guardian has the limits described above.
- **Protect your data.** Keep credentials private, review configuration changes and back up important profiles. Switching routes or automatically closing guarded tabs can interrupt work and discard unsaved content.
- **Provided as is.** OmniLink is distributed without warranty, to the extent stated in its [GPL license](LICENSE). You remain responsible for how you configure and use it.

## License

[GPL-3.0-or-later](LICENSE). OmniLink embeds sing-box under GPL-3.0-or-later. It is an independent project and is not affiliated with or endorsed by sing-box or Surge.

### LAN devices

Use the **Devices** page to share the HTTP/SOCKS5 proxy with other devices,
inspect traffic by source IP and choose a per-device route. See
[LAN proxy devices](docs/lan-devices.md) for setup and limitations.

### Configuration backups

Open Settings → Backup & restore to export a file, inspect changes before
importing, or roll back through the ten retained local recovery points.
Exports omit credentials by default; a full export can be encrypted with a
passphrase. See [Backup and restore](docs/backups.md)
for privacy, CLI usage and activation-state behavior.

## Acknowledgements

OmniLink is a fork of [Linker](https://github.com/chenhg5/linker) by chenhg5, with mihomo core support added. Thanks to the original author for the excellent agent-friendly foundation.

### FlClash-style dashboard (v0.7.4)

The home page now uses a FlClash-style dark dashboard: narrow icon rail,
network speed card, large system-proxy / enhanced-mode toggles, larger type,
a taller outbound-mode card with split-traffic stats (proxy/direct/block) and
recent connections, and an editable site-test card (Google, YouTube, GitHub,
ChatGPT, Baidu by default) with real latency checks.

### Tray icon state colours (v0.7.5)

On Windows and Linux the tray icon changes colour with what is
intercepting traffic: grey when off, teal with the system proxy on, and
purple in enhanced (TUN) mode, which wins when both are on.

### Link diagnosis and privacy mode (v0.7.6)

Choose **Add website** in Link diagnosis to save a shortcut and diagnose
it immediately. Enter a domain, IP or HTTP(S) URL and an optional name.
Shortcuts stay in this browser or desktop app. Only the scheme, host and
port are used for the request. Click × to remove a custom shortcut.

**Link diagnosis** (More → Link diagnosis) follows one domain or IP from
this computer to the exit: the DNS plan and live answer, the rule it hits,
the outbound group and node, the measured exit, and segment timings
(connect / TLS / first byte) of a live request through the proxy, plus the
failed connections of the last 15 minutes with one-click rule fixes
(confirmed before anything changes). With the core off it still explains
the route and DNS plan offline and says what it could not measure. The
same diagnosis is available as `omnilink net trace --host chatgpt.com`
and the MCP `trace_host` tool.

**Privacy mode** (the eye button at the bottom of the left rail, or
Settings → Privacy mode) masks exit IPs and regions, node and
subscription names, subscription links, and domains/IPs across the UI for
screenshots, while latency, traffic, switches, core type and plan expiry
stay readable. The switch is kept by the daemon, and MCP tool results are
redacted the same way while it is on. Turning it off restores the plain
text at once and never touches the connection.

Both features' design was inspired by
[Xrose](https://github.com/zuoxinyu/xrose) (GPL-3.0, like OmniLink);
the implementation here is original.

### Subscription switching and three ways to add (v0.7.8)

Clicking a subscription card now switches to that subscription alone
(FlClash-style): only its nodes are compiled into the running config,
for every core. The card in use is marked with a teal border, tinted
background, an "In use" badge and a check. The choice is remembered
across restarts (existing installs start on their first subscription),
each subscription remembers the line you last used on it, and a switch
that fails rolls back to the previous subscription. Other subscriptions
keep updating and showing their plan usage. CLI: `omnilink sub use
--name <name>`; MCP: `use_subscription`.

Adding a subscription now has three tabs: **Link** (preview the node
count before confirming), **File** (drag in a local Clash `.yaml`/`.yml`;
a copy is kept in OmniLink's data directory, marked "Local file", never
auto-updated, replaceable later) and **QR code** (drag or paste an image;
it is decoded locally with jsQR, never uploaded, and the decoded https
link is shown for confirmation before anything is saved).

The title bar is slimmer: the sidebar collapse button sits at its top
left, the brand mark lives at the top of the rail without the name, and
the mark turns teal while connected (grey-blue otherwise), with the
connection state shown only under it.

### Dashboard exit IP, memory and LAN cards (v0.7.9)

The dashboard's current-line card is now "Current line · Exit" (top
left): the exit IP with a flag, a network-type label (home broadband /
mobile / airport node / datacenter) and a quality badge (good / fair /
poor), FlClash-style. The type and quality come from the exit IP's
ASN attributes via ipquery.io (only the exit IP is sent, results are
cached locally for a day; unknown stays unknown). Privacy mode masks
the address. Core info moved to the middle, and a new memory card
shows total / app / core memory (external Concord/Xray processes are
measured separately; embedded cores say "built-in"). The outbound
mode is now a row of pills inside the system-proxy card, and the
bottom-left card shows the LAN IP with a LAN-proxy switch wired to the
existing allow-lan setting.

### Bigger window, remembered geometry (v0.7.10)

The main window now opens at 1280×860 by default and remembers its
size and position (including maximised) across restarts; a remembered
place that no longer fits any screen is pulled back into view. The
exit card drops the duplicated location line under the node name and
its eye toggle — masking is the sidebar privacy switch's job.
