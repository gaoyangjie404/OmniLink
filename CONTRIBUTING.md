# Contributing to OmniLink

OmniLink is a fork of [chenhg5/linker](https://github.com/chenhg5/linker),
GPL-3.0-or-later. Coding-agent and contributor guidance lives in
[AGENTS.md](AGENTS.md); read it before changing code.

Naming convention: user-facing text, docs and release assets say
**OmniLink**; internal identifiers keep the historical **linker** name
(Go module path `github.com/chenhg5/linker`, `cmd/linker`,
`LINKER_HOME`, the data directory, `linker://` links, `linker.*`
localStorage keys). This is intentional compatibility, not an oversight:
do not rename internal identifiers in drive-by refactors. See
"Naming: OmniLink outside, linker inside" in AGENTS.md.

Before finishing a change: `make vet`, `make test`, and for UI changes
rebuild the embedded UI (`make web`) and run
`node scripts/selftest-pages.cjs`.
