<div align="center">
  <img src="cmd/linker-app/build/icon-256.png" width="112" alt="OmniLink app icon" />
  <h1>OmniLink</h1>
  <p><strong>Dual-core proxy client for people and agents.</strong></p>
  <p>sing-box + mihomo built in · Desktop app · CLI · Local API · MCP</p>
  <p><strong>English</strong> · <a href="README.zh-CN.md">简体中文</a> · <a href="README.zh-TW.md">繁體中文</a></p>
  <p>
    <a href="https://github.com/gaoyangjie404/OmniLink/releases/latest"><img src="https://img.shields.io/github/v/release/gaoyangjie404/OmniLink?style=flat-square&color=7891ad" alt="Latest release" /></a>
    <a href="LICENSE"><img src="https://img.shields.io/badge/license-GPL--3.0--or--later-7891ad?style=flat-square" alt="License: GPL-3.0-or-later" /></a>
  </p>
  <p><a href="https://github.com/gaoyangjie404/OmniLink/releases/latest">Download</a> · <a href="#quick-start">Quick start</a> · <a href="docs/agent-setup.md">Connect your agent</a></p>
</div>

---

OmniLink is a fork of [Linker](https://github.com/chenhg5/linker) with a second proxy core added. Both **sing-box** and **mihomo** are compiled into the same executable — no sidecar binary to download or place by hand — and you can switch between them in Settings → Proxy core. Switching restarts the core automatically and rolls back if the new core fails to start.

## Features

- **Dual core**: sing-box and mihomo built in, one-click switching in Settings, automatic rollback on failure.
- **Home controls**: connect/stop button on the home page, Rule / Global / Direct modes, current line with latency, live traffic and per-app connections.
- **Geo databases**: when mihomo rules need GEOIP/GEOSITE data, download it from the banner shown while switching or from the Geo database row in Settings, with progress and retry.
- **Material UI**: FlClash-inspired interface — rounded cards, capsule buttons, latency color coding (green/yellow/red), page-level scrolling, light/dark themes and accent colors.
- **Merge / Script overrides**: YAML merge fragments and JavaScript `main(config, profileName)` scripts, global and per-subscription, applied to both cores. Script errors fall back to the original config instead of blocking startup. Design follows Clash Verge Rev.
- **Rules**: searchable rule list (filter by type, content or policy), custom rules that take priority over subscription rules, and rule-set references, effective on both cores.
- **Agent layer**: CLI, local HTTP API and MCP server over the same engine, so an AI agent can check status, switch cores/nodes and edit rules. See [agent setup](docs/agent-setup.md).
- **Subscriptions & profiles**: import share links, subscriptions and Clash/mihomo configurations; readable YAML profile; configuration backup and restore.
- **Enhanced mode (TUN)**: routes all app traffic through a virtual NIC, including apps that ignore the system proxy. On Windows this currently requires administrator rights (UAC prompt); a one-time service install is not yet available.

Protocols include VLESS (REALITY / Vision), VMess, Shadowsocks (including 2022), Trojan, Hysteria2, TUIC, SOCKS5 and HTTP(S), subject to each core's support.

## Download

Get the Windows amd64 package from **[the latest release](https://github.com/gaoyangjie404/OmniLink/releases/latest)**: `OmniLink-v<version>-windows-amd64.zip` contains `OmniLink.exe` (GUI), `omnilink-cli.exe` (CLI), a README and `SHA256SUMS.txt`. Both cores are inside the executables; nothing else to download.

Notes for Windows:

- The build is unsigned, so SmartScreen may warn on first launch: choose **More info → Run anyway**.
- Microsoft WebView2 is required (included with current Windows 10/11).
- Close other proxy clients' system proxy / TUN before starting, so they do not fight over the system proxy.
- Enhanced mode (TUN) needs administrator rights and will prompt for elevation.

Other platforms build from source (see below); prebuilt packages are currently published for Windows amd64.

## Quick start

1. Extract the zip and run `OmniLink.exe`.
2. Import a subscription or share links.
3. Press **Connect** on the home page (default core: sing-box) and check browsing works.
4. Optional: Settings → Proxy core → switch to **mihomo**. If a geo database download banner appears, download it and the switch completes automatically.
5. Use **Stop** on the home page to disconnect without quitting the app.

## Build from source

Requirements: Go and Node.js.

```bash
make web          # build the React frontend into internal/webui/dist
make windows-app  # cross-compile the Windows GUI (amd64 by default)
```

The frontend build output is embedded into the Go binary, so always run `make web` after changing `web/src`. The Windows GUI is linked as a GUI-subsystem executable (no console window).

## Responsible use

Use OmniLink only for lawful, authorized network access and administration, and comply with applicable laws and service terms. OmniLink does not provide proxy services; you choose your nodes, subscriptions and rules, and their operators may observe traffic metadata. A proxy does not guarantee anonymity or access to any service. The software is provided as is, without warranty, under the GPL license below.

## License

[GPL-3.0-or-later](LICENSE). OmniLink embeds sing-box and mihomo, both under GPL-3.0-or-later. It is an independent project and is not affiliated with or endorsed by sing-box, mihomo, Clash Verge Rev or FlClash; their designs were referenced for the override and rules features.

## Acknowledgements

OmniLink is a fork of [Linker](https://github.com/chenhg5/linker) by chenhg5, with mihomo core support and the features above added. Thanks to the original author for the excellent agent-friendly foundation.
