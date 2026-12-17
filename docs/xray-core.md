# Xray core

Xray is an optional third engine. It is not linked into the OmniLink CLI,
daemon, desktop app, or the other workers. The Windows Core Preview uses
`omnilink-core-xray.exe` as an unprivileged stdio worker and launches the
separately shipped upstream `xray-engine.exe`. The official binary, its
licence and its Geo data are built into the portable **package**, not into
OmniLink's executable. Ordinary Xray proxy mode never runs in the Helper.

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

Ordinary mode supports desktop TCP proxying. Its connection list represents the TCP clients seen by
the local adapter; it does not infer the destination or process when the
upstream engine doesn't report it. Raw engine-specific configuration overrides
for the other cores must be disabled before switching. As with other engine
changes, first dry-run the switch to see validation results and warnings.

## Experimental Linux enhanced mode

The stable Linux amd64 Helper can run the native TUN inbound with administrator
provisioning and an operational systemd-resolved. Preview Helpers, Windows,
macOS, Android and iOS do not expose this capability. The ordinary user worker
continues to reject TUN configurations.

An administrator installs the verified Linux amd64 v26.11.9 release (see
[upstream release](https://github.com/XTLS/Xray-core/releases/tag/v26.11.9))
as `/usr/local/libexec/omnilink-xray/xray-engine` with its Geo files at
`resources/xray/{geoip.dat,geosite.dat}` below that root. The Helper verifies
the pinned digests compiled into OmniLink before execution. Files and every
parent directory must be root-owned, must not be writable by group or others,
and must not be symlinks. After provisioning, a root-controlled regular file
`/usr/local/libexec/omnilink-xray/enable-tun` opts in on the next Helper start.
OmniLink does not copy the unprivileged worker into this location or create
the marker automatically. The protected engine is updated only with a new
matching OmniLink Helper and administrator installation.

The Helper validates a closed JSON schema before checking or starting the
engine. It refuses external certificate and rule files, disk logging,
non-loopback proxy listeners, and control endpoints. Its DNS journal records
the specific TUN link before setting link-local resolver policy; it restores
DNS before stopping the child. Native routes are bound to that interface.
Xray TUN does not enable system packet forwarding.

Use the native stack. The MTU defaults to 1500 and can be set from 1280 to
9000. Use IP-literal proxy endpoints and a supported IP-literal DNS
upstream so name resolution does not recurse into the tunnel. In rule or
global mode, turn off Fake IP. This mode uses split default routes and
requires `tun_strict_route: false`; it is not a kill switch. Desktop gateway
and special Tailscale routing are not supported. TUN flows do not appear
in the ordinary local TCP connection counter.
