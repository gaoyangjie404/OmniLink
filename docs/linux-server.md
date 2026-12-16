# OmniLink on a Linux server

Run OmniLink on a Linux server without a desktop (Ubuntu, Debian, Fedora and
others with systemd; amd64 or arm64) and manage it from a browser: lines,
subscriptions, groups, rules, requests, logs and settings, in the same web UI
as the desktop app.

`omnilink server install` sets this up: a systemd service that runs
`omnilink daemon run` as its own user, with the web UI on port 9099 behind a
password.

## Install

Download the CLI archive for the server's architecture from the
[releases](https://github.com/gaoyangjie404/OmniLink/releases)
(`omnilink_<version>_linux_amd64.tar.gz` or `..._linux_arm64.tar.gz`), then:

```sh
tar xzf omnilink_<version>_linux_amd64.tar.gz
cd omnilink_<version>_linux_amd64
sudo ./omnilink-linux-amd64 server install
```

It asks for the web password (twice), then:

1. creates the system user `omnilink` (no login shell);
2. creates `/var/lib/omnilink` (mode 0700, owned by `omnilink`): the profile,
   subscriptions and web password live there, and OmniLink writes its files
   with mode 0600;
3. copies the binary to `/usr/local/bin/omnilink`;
4. writes `/etc/systemd/system/omnilink.service`, enables it and starts it.

Then open `http://<server address>:9099/` and sign in.

To see what it would do first: `omnilink server install --dry-run` (no root
needed; it prints every step and the unit file). To script it, pass the
password on stdin:

```sh
printf '%s\n' "$PW" | sudo ./omnilink-linux-amd64 server install --password-stdin
```

| Flag | Default | |
| --- | --- | --- |
| `--web-addr` | `0.0.0.0:9099` | Where the web UI listens: `address:port`, or `interface:port` (`eth0:9099`). Anything beyond loopback needs a web password; install refuses without one. |
| `--home-dir` | `/var/lib/omnilink` | The service's data folder. |
| `--user` | `omnilink` | The system user it runs as (created when missing; never root). |
| `--bin` | `/usr/local/bin/omnilink` | Where the binary is installed. |
| `--password-stdin` | | Read the web password from the first line of stdin (it also changes an existing one). |

`omnilink server status` shows whether the service runs, its web address,
whether a password is set and the installed version.

## Open the web UI safely

The web UI is plain HTTP. With a password, sign-in is rate limited (after 5
wrong passwords from one address each try waits longer, up to 5 minutes) and
sessions end after 12 hours without use, but anyone on the path can read the
traffic. Choose by where the server is:

- **Home or office network you trust:** the default (`0.0.0.0:9099`) with a
  password is fine. Do not forward the port from the internet.
- **Server on the internet (a VPS):** keep the web UI on loopback and reach it
  through SSH or a reverse proxy with HTTPS:

  ```sh
  sudo omnilink server install --web-addr 127.0.0.1:9099
  ```

  - **SSH tunnel** (nothing else to set up): on your computer run
    `ssh -N -L 9099:127.0.0.1:9099 you@server` and open
    `http://127.0.0.1:9099/`.
  - **HTTPS reverse proxy**, for example Caddy (it gets a certificate itself):

    ```
    omnilink.example.com {
        reverse_proxy 127.0.0.1:9099
    }
    ```

    or nginx:

    ```
    location / {
        proxy_pass http://127.0.0.1:9099;
        proxy_set_header Host $host;
    }
    ```

    Set a web password here too (`--password-stdin`, or `web password`
    below): the reverse proxy makes the web UI public.

Change the password later (sessions signed in with the old one end):

```sh
sudo -u omnilink omnilink --home /var/lib/omnilink web password
```

## Use it as a gateway

Other devices can use the server as their proxy: in the web UI open
**Devices** and turn on **Allow LAN access**. Devices then set their HTTP/SOCKS proxy
to `<server address>:<mixed port>` (shown on that page; 7890 unless changed in
Settings › Network). Open that port in the server's firewall only for networks
you trust: anyone who reaches it can use your lines.

Enhanced mode (TUN) is not available for the service: it runs as an
unprivileged user without capabilities.

## What the web UI shows on a server

The service runs with `--server`, so the web UI hides what needs a desktop:
the system proxy switch, open at login, the menu bar and enhanced mode, and
says why in Settings. Everything else works as in the app.

## The CLI on the server

The service keeps its data in `/var/lib/omnilink`; run the CLI as its user with
that home:

```sh
sudo -u omnilink omnilink --home /var/lib/omnilink status
sudo -u omnilink omnilink --home /var/lib/omnilink sub add --url '<subscription URL>'
```

Logs go to the journal: `journalctl -u omnilink -f`.

## Upgrade

Download the new release's CLI archive and run `server install` from it
again. It keeps the settings it was installed with (address, home, user)
unless you pass them again, replaces the binary and restarts the service:

```sh
sudo ./omnilink-linux-amd64 server install
```

The web UI tells you when a new version is out; it does not replace the
binary itself.

## Back up

The web UI's **Backups** page exports and restores a backup and can send
scheduled backups to WebDAV ([Backups](backups.md)). To copy everything,
stop the service and archive its home:

```sh
sudo systemctl stop omnilink
sudo tar czf omnilink-backup.tgz -C /var/lib omnilink
sudo systemctl start omnilink
```

The archive holds your lines' passwords and subscription addresses: keep it
private.

## Uninstall

```sh
sudo omnilink server uninstall          # stops and removes the service and the binary; keeps /var/lib/omnilink and the user
sudo omnilink server uninstall --purge  # also removes /var/lib/omnilink and the user
```

Both take `--dry-run`. Uninstall only removes a unit that `server install`
wrote.

## Open it in myco

On a computer that runs a myco agent, `myco page serve --port 9099 --name
"OmniLink"` makes the web page a live page in the myco App. myco drops
cookies on the way, so the page keeps its session in the tab instead; sign
in with the same password.

## Without systemd

`server install` needs systemd. With another init system, run the daemon
yourself as an unprivileged user:

```sh
omnilink --home /var/lib/omnilink web password
omnilink --home /var/lib/omnilink daemon run --web-addr 0.0.0.0:9099 --server
```

On OpenWrt use the package instead: [OmniLink on OpenWrt](openwrt.md).
