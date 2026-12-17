# Xray core

Xray is an optional third engine. It is not linked into the OmniLink CLI,
daemon, desktop app, or the other workers. The Windows Core Preview uses
`omnilink-core-xray.exe` as an unprivileged stdio worker and launches the
separately shipped upstream `xray-engine.exe`. The official binary, its
licence and its Geo data are built into the portable **package**, not into
OmniLink's executable. Xray never runs in the privileged Helper.

For a local CLI build, run `make build`, then `make xray-engine`. This
installs the exact SHA-256-verified upstream release alongside `bin/linker`,
with its Geo resources in `bin/resources/xray`. For an app built locally,
set `XRAY_DEST` to the folder containing its executable before signing the app.
Set `XRAY_ARCHIVE=/absolute/path/to/upstream.zip` for an offline build; it must
match the same pinned release and architecture. The portable Windows build uses
`make windows-core-preview`, with either `GOARCH=amd64` or `GOARCH=arm64`.

In Settings, unavailable engines show a reason. With the daemon running:

```bash
omnilink core list
omnilink core switch --core xray --dry-run
omnilink core switch --core xray
```

Xray supports VLESS (including supported Vision, REALITY and XHTTP
configurations), VMess, Shadowsocks, Trojan and SOCKS/HTTP outbounds.
Manual selection uses native router overrides; latency groups use Xray's
observatory. Smart and fallback groups are approximated by measured latency;
unavailable transport or protocol options block the affected outbound instead
of routing it directly. Unsupported routing rules or privacy-sensitive
settings cause validation to fail rather than silently dropping a rule.

This integration supports normal desktop TCP proxy mode, not TUN, gateway,
UDP relay, or mobile. Its connection list represents the TCP clients seen by
the local adapter; it does not infer the destination or process when the
upstream engine doesn't report it. Raw engine-specific configuration overrides
for the other cores must be disabled before switching. As with other engine
changes, first dry-run the switch to see validation results and warnings.
