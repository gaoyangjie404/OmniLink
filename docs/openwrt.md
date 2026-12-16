# OmniLink on OpenWrt

OmniLink runs on OpenWrt routers as a package: a background service that routes the traffic of every device on the LAN by your rules, with nothing to install on the devices. Phones, TVs and consoles just join the Wi-Fi.

Manage it in a browser on the LAN (OmniLink's own pages, the same as in the desktop app, behind a password) or over SSH with the `omnilink` command, the same CLI as on a computer. See [the research](research-openwrt.md) for the design and measurements.

## Requirements

- OpenWrt 23.05 or 24.10 (opkg packages).
- 256 MB of RAM or more. 128 MB works with small rule lists.
- About 45 MB of free flash (the package is 15 MB; the program 43–45 MB once installed). Most routers with 128 MB or more of NAND flash have room; 16/32 MB NOR flash routers do not.
- arm64 (aarch64), armv7 or x86-64.
- Kernel modules `kmod-tun`, `kmod-nft-core` and `kmod-nft-nat`, which opkg installs with the package from OpenWrt's feed.

## Install

Download `omnilink_<version>_openwrt_<arch>.ipk` for your router's CPU from the release (`arm64` for aarch64 routers such as MediaTek Filogic or Qualcomm IPQ60xx, `armv7` for older ARM routers, `amd64` for x86 boxes) and check it against `SHA256SUMS`. Then either upload it in LuCI (System, Software, Upload Package) or:

```bash
opkg update
opkg install /tmp/omnilink_<version>_openwrt_arm64.ipk
```

The package installs on any CPU, so pick the right file: if it is for another CPU, the install stops with a message saying which file this router needs (remove it with `opkg remove omnilink` and install that one).

The service starts at once and at every boot. Its data, including the profile, is in `/etc/omnilink`; it is kept across package upgrades and sysupgrade.

## The web page

Set a password once, over SSH:

```bash
omnilink web password        # asks twice; or: printf '%s\n' "$PW" | omnilink web password
```

On packages before v0.3.31 the command needs the service's data folder: `omnilink --home /etc/omnilink web password` (without it the password went to `/root/.config/omnilink` and the page kept asking for one). The sign-in page shows the exact command for your router.

Then open `http://<router address>:9099` (for example `http://192.168.1.1:9099`) on a computer or phone on the LAN and sign in. The pages are the desktop app's; **Settings** has **Sign out**.

- The page is served on the LAN network's address only (`br-lan`), not on the WAN. `option web` changes that (below).
- It is plain HTTP, like LuCI without HTTPS: the password and the pages cross the LAN unencrypted. Use it only on a LAN you trust, and **do not forward port 9099 to the WAN** (no port forward, no firewall rule opening it): from the internet, use a VPN into your network instead.
- A wrong password is slowed down: after 5 from one address each try waits longer (2 s, 4 s, ... up to 5 minutes), one address can have only one try checked at a time, and at most 30 tries a minute are taken from all addresses together.
- A session ends after 12 hours without use, after 7 days in any case, when you sign out, or when the password changes (`omnilink web password` again). `omnilink web password --clear` removes the password: nobody can sign in.
- The password is stored as a bcrypt hash in `/etc/omnilink/web-password` (mode 600). The API token in `/etc/omnilink/daemon.json` stays on the router's loopback for `omnilink` and agents; it does not work on the web address.

## Set it up

In the web page, or over SSH with `omnilink` as on a computer (`omnilink --help`):

```bash
omnilink sub add --name my-subscription --url "https://..." --group Proxy
omnilink status
```

Then turn on router mode: on the web page's **Devices** page (Router mode), with `omnilink gateway on`, or in `/etc/omnilink/profile.yaml` (`omnilink profile get` / `omnilink profile set`, see [Router mode](profile.md#router-mode-gateway)):

```yaml
gateway:
  enabled: true
  interfaces: [br-lan]
```

and let OpenWrt's DNS server forward the LAN's lookups to OmniLink while it runs:

```bash
uci set omnilink.main.lan_dns=1
uci commit omnilink
/etc/init.d/omnilink restart
```

From then on, every device on `br-lan` goes through OmniLink's rules. The **Devices** page lists the LAN's devices, named from the router's DHCP leases with their MAC addresses, with their traffic and recent requests, and lets you pick how each one connects (follow the rules, the Home page's line, a country, direct or blocked). A choice goes by IP address, so give a device a fixed address (LuCI: Network, DHCP and DNS, Static Leases) to keep it. The page warns when router mode is on but the LAN's DNS does not go to OmniLink yet. On the console: `omnilink device list`, `omnilink device route --ip … --via …`, `omnilink request list`.

## Settings (/etc/config/omnilink)

| Option | Default | |
|---|---|---|
| `enabled` | `1` | start at boot |
| `lan_dns` | `0` | dnsmasq forwards the LAN's DNS to OmniLink while it runs (a file in `/tmp`). When the daemon exits for any reason (stopped, crashed, or procd gave up restarting it) the file is removed and dnsmasq answers from its usual upstream again, so the LAN keeps DNS |
| `dns_server` | `127.0.0.1#1053` | where dnsmasq forwards; matches `gateway.dns_listen` |
| `memlimit` | empty | the daemon's `GOMEMLIMIT`; empty is a quarter of the RAM, between 32 and 256 MiB |
| `web` | `lan` | where the web page is served: `lan` (the address of OpenWrt's `lan` network, once it has one), `off`, or `address:port` |
| `web_port` | `9099` | the web page's port with `web lan` |

## Service

```bash
/etc/init.d/omnilink restart     # or stop, start
logread -e omnilink              # the daemon's log
```

If the daemon exits, procd starts it again and it resumes the core. Stopping the service removes the DNS forwarding, so the LAN falls back to plain DNS.

## Updates and removal

Install a newer `.ipk` the same way; the profile stays. OmniLink does not update itself on a router and does not look for new releases (the service runs `omnilink daemon run --no-updates`). `opkg remove omnilink` stops it and removes the program; `/etc/omnilink` and an edited `/etc/config/omnilink` remain until you delete them.
