# Connect an agent to OmniLink

This page is written for AI agents (Claude Code, Codex, ...). A person gives their agent one
prompt, for example:

> Read https://raw.githubusercontent.com/chenhg5/linker/main/docs/agent-setup.md and follow it
> to connect to OmniLink. When done, run `omnilink status` and tell me the result.

Agent: follow the steps in order, run each command, and stop to ask the person only where a
step says so. Do not print subscription URLs, node passwords or tokens.

## 1. Find the `omnilink` CLI

```bash
command -v omnilink || ls ~/.local/bin/omnilink /Applications/OmniLink.app/Contents/Resources/omnilink 2>/dev/null
```

- Found in `~/.local/bin` or inside `/Applications/OmniLink.app`: use that path. The OmniLink app
  links its CLI into `~/.local/bin` each time it starts; if `~/.local/bin` is not on `PATH`,
  call it by full path or add it to `PATH` for this session.
- Not found, macOS, and `/Applications/OmniLink.app` exists: ask the person to open the OmniLink
  app once (it installs the CLI), then check again.
- Not found otherwise: install it from source (needs Go; Go downloads the right toolchain):

  ```bash
  go install -tags with_gvisor,with_quic,with_utls,with_wireguard,with_clash_api,with_dhcp \
    github.com/chenhg5/linker/cmd/linker@main
  ```

  In mainland China, set `GOPROXY=https://goproxy.cn,direct` for that command.
  The binary lands in `$(go env GOPATH)/bin`.

Check: `omnilink version` prints a version.

## 2. Install the OmniLink skill

```bash
omnilink skill install
```

This writes `SKILL.md` to `~/.claude/skills/omnilink/` and/or `~/.codex/skills/omnilink/` (every
agent found on this computer; `--agent claude` or `--agent codex` to pick). It teaches future
sessions how to use OmniLink safely. The current session can read it with `omnilink skill show`.

## 3. Optional: connect over MCP

For clients that prefer tools over a shell. The MCP tools cover everything the app does
(status and traffic, request history and data usage, routes for sites, apps and LAN devices,
rules, policy groups and chains, latency and speed tests, network policies, subscriptions,
settings, logs, recovery points and restores); the skill (`omnilink skill install`) maps typical tasks to
both the CLI commands and the tools:

```bash
claude mcp add omnilink -- omnilink mcp        # Claude Code
```

Other MCP clients: run `omnilink mcp` as a stdio server.

## 4. Check the connection

```bash
omnilink status
```

- Exit code 0: connected. Report the mode, whether OmniLink is on, and the policy groups.
- Exit code 6 (`omnilink daemon is not running`): OmniLink is not running. Ask the person to open
  the OmniLink app (on a machine without the app: `omnilink daemon run` in the background).

Then tell the person what you can do now, for example: "which node does a site use", "find the
fastest node", "send this app through that node", "show live connections".

## Rules for agents

- Read before you change: `omnilink status`, `omnilink route explain`, `omnilink rule list`.
- Preview changes with `--dry-run`; state-changing commands support it (exit code 10 = ok).
- Do not stop OmniLink, turn off the system proxy, close connections or delete nodes and
  subscriptions unless the person asked: it cuts their network.
- Addresses that carry a token (subscriptions, modules, rule lists) can stay out of the command
  line, where `ps` and shell history see them: `--url -` reads the address from stdin and
  `--url-file` from a file's first line.
- `omnilink schema` describes every command as JSON (`--brief`: names and summaries only;
  `--command "<noun> <verb>"` or `--noun <noun>`: part of it; `schema_version` changes only when a
  field is removed or changes meaning; flags with fixed values list them in `enum`;
  the CLI refuses other values with exit 2 before asking the daemon); errors carry a
  `suggestion` to follow. Usage errors, including a mistyped global flag, are JSON on stderr too.
- On/off settings (`settings set`, `notification set`) take `--name` to turn on and `--no-name`
  to turn off; `--name true|false` still works. Flags left out keep their value.
- Verbs mean the same everywhere: `list` many things, `show` one thing or a summary, `get` the raw
  profile (`profile show` is the same command), `set` add-or-replace, `add` / `remove`,
  `on` / `off`, `check` without changing anything. Other names are aliases, listed under
  `aliases` in `omnilink schema` (`subscription use` for `sub use`, `profile backups` for
  `profile list-backups`).
- When something fails, read the log before guessing: `omnilink log list --level warn` (MCP
  `get_logs`); `omnilink log tail` follows it. Lines are masked as they come in, so they can be
  quoted back to the person. `omnilink diag export` makes a report safe to send to support.
- Help at every level: `omnilink --help`, `omnilink <noun> --help` (or `omnilink help <noun>`) lists a
  noun's verbs, `omnilink <noun> <verb> --help` (or `omnilink help <noun> <verb>`) gives flags and an
  example; `omnilink --version` prints the version.
