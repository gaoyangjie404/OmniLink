# Concord core (experimental)

OmniLink can switch to a fourth, experimental proxy core:
[Concord](https://github.com/concord-net/concord), a Rust engine that
reads Clash YAML profiles like mihomo. It is the core FlClash moved
to, and OmniLink offers it as a trial beside sing-box (default),
mihomo and Xray — it does not replace any of them.

## How it runs

- Concord is **not** linked into OmniLink. It runs as a separate,
  pinned upstream engine, `concord-engine.exe` beside the app on
  Windows (`concord-engine` elsewhere), installed by
  `scripts/install-concord-engine.py` / `make concord-engine`, which
  verifies the release SHA-256 before installing. The pinned release
  is **v0.1.0+3**; the engine does not auto-update, and in-app
  OmniLink updates replace only `OmniLink.exe`, so keep the whole
  package together and do not move `OmniLink.exe` away from
  `concord-engine.exe`, `xray-engine.exe` and `resources/`.
- The upstream binary is **unsigned**; Windows SmartScreen or
  antivirus may warn on first run. `resources/concord/SOURCE.txt`
  records the source URL and SHA-256 to verify against.
- It runs as an ordinary user process, never elevated. **Enhanced
  mode (TUN) is unavailable while Concord is selected** — the switch
  is disabled with a hint, and a profile that asks for TUN runs in
  normal (system proxy) mode under Concord. Use sing-box or mihomo
  for TUN.
- OmniLink compiles the same Clash YAML it makes for mihomo, with a
  Concord variant: smart groups stay native `type: smart` (mihomo
  downgrades them to url-test), GEOIP reads `geoip.metadb` via
  `geox-url`, and `dns.fallback-filter` is written out explicitly.
  Merge/Script overrides apply as YAML, as with mihomo. A raw
  override that enables `tun:` or `mitm:` is refused with a clear
  error; Concord's HTTPS interception is not offered in OmniLink.
- Geo databases (`geoip.metadb`, `GeoSite.dat`, `ASN.mmdb`) live in
  the `concord` folder of the OmniLink data directory. Bundled copies
  under `resources/concord/` seed it on first start; anything still
  missing is downloaded by Concord itself from MetaCubeX
  meta-rules-dat (the `geox-url` defaults).

## Skipped nodes

Concord skips nodes it does not support (for example some Shadowsocks
ciphers or niche protocols) instead of rejecting the whole profile.
OmniLink surfaces every skip: the switch result and the status
warnings name the node, a group left empty fails the switch and rolls
back to the previous core, and a selected node that was skipped is
reported with the member used instead. The engine's raw log is not
forwarded (it can carry node names and subscription details);
categorised lines appear in the log instead.

## Switching

Settings → Proxy core → **Concord (trial)**, or
`linker core switch --core concord`. If the engine is missing,
Settings shows why it is unavailable. A failed switch restores the
previous core automatically.

Concord is GPL-3.0-or-later; see `THIRD-PARTY-NOTICES.md` and
`resources/concord/` in the package for its licence and provenance.
