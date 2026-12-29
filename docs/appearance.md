# Appearance

Settings → **Appearance** sets light, dark or the computer's choice, and the
**Accent colour**: the highlight on cool neutral surfaces. It colours
primary buttons, links, switches, the current item and the keyboard focus
ring.

## Accent colours

| Accent | Light mode (RGB) | Dark mode (RGB) |
| --- | --- | --- |
| Mist blue (`mist`, default) | 9 91 220 | 132 180 255 |
| Sage (`sage`) | 94 118 101 | 150 182 158 |
| Mint (`mint`) | 83 119 116 | 142 186 180 |
| Clay (`clay`) | 138 105 88 | 212 170 148 |
| Black and white only (`mono`) | the text colour, 22 29 49 | the text colour, 237 241 253 |

Each accent also has a second tone, `--accent2`: darker than the accent in
light mode, lighter in dark mode. Two more tokens are built from them:

- `--accent-ink` (`text-accent-ink`) is text on an accent tint (a badge or
  chip with `bg-accent/10`, `/15` or `/20`): `--accent2` in light mode,
  where the accent itself falls just short of 4.5:1 on a tint, and the
  accent in dark mode, as before.
- `--accent-hover` at `--accent-hover-alpha` is a primary button under the
  pointer: `--accent2` in light mode (it used to be the accent at 90%,
  which left button text at about 3.7:1), the accent at 90% in dark mode,
  as before.

## Contrast

WCAG 2 contrast ratios, rounded down. Normal text needs 4.5:1 (AA), the focus
ring 3:1 against what is around it. The page is `--bg` (light 244 246 253,
dark 16 20 31), the panel (cards, dialogs) `--panel` (light 255 255 255, dark
27 33 49). Button text is `--bg` on the accent; under the pointer, `--bg` on
`--accent-hover` at its opacity over the panel or the page, whichever is
lower. Ink is `--accent-ink`. The tint is the accent at 15% over the panel
(selected states such as the Logs page's level badge). The focus ring is the
accent at 85% opacity over the panel or the page. The column in brackets is
for reference only: the UI does not put `text-accent` on a tint.

| Accent | Theme | Button text | Button text, hover | Accent text on panel | Accent text on page | Ink on panel | Ink on page | Ink on tint | accent2 on panel | accent2 on page | (accent text on tint) | Focus ring vs panel | Focus ring vs page |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| mist | light | 5.49 | 8.05 | 5.92 | 5.49 | 8.69 | 8.05 | 6.92 | 8.69 | 8.05 | 4.72 | 4.48 | 4.21 |
| mist | dark | 8.71 | 7.25 | 7.60 | 8.71 | 7.60 | 8.71 | 5.64 | 9.70 | 11.11 | 5.64 | 5.89 | 6.59 |
| sage | light | 4.57 | 6.17 | 4.93 | 4.57 | 6.66 | 6.17 | 5.51 | 6.66 | 6.17 | 4.08 | 3.66 | 3.45 |
| sage | dark | 8.30 | 6.92 | 7.24 | 8.30 | 7.24 | 8.30 | 5.43 | 9.29 | 10.64 | 5.43 | 5.62 | 6.29 |
| mint | light | 4.56 | 6.13 | 4.93 | 4.56 | 6.62 | 6.13 | 5.47 | 6.62 | 6.13 | 4.07 | 3.66 | 3.45 |
| mint | dark | 8.61 | 7.17 | 7.51 | 8.61 | 7.51 | 8.61 | 5.59 | 9.45 | 10.83 | 5.59 | 5.82 | 6.51 |
| clay | light | 4.58 | 6.21 | 4.95 | 4.58 | 6.71 | 6.21 | 5.55 | 6.71 | 6.21 | 4.09 | 3.68 | 3.47 |
| clay | dark | 8.73 | 7.26 | 7.62 | 8.73 | 7.62 | 8.73 | 5.68 | 9.46 | 10.84 | 5.68 | 5.89 | 6.59 |
| mono | light | 15.50 | 15.50 | 16.74 | 15.50 | 16.74 | 15.50 | 12.33 | 16.74 | 15.50 | 12.33 | 10.51 | 9.93 |
| mono | dark | 16.29 | 13.27 | 14.21 | 16.29 | 14.21 | 16.29 | 9.13 | 14.21 | 16.29 | 9.13 | 10.59 | 11.91 |

`internal/webui/contrast_test.go` reads the colours from `web/src/index.css`,
fails when a pair drops below its threshold and prints this table with
`go test -v -run TestAccentContrast ./internal/webui`. It also fails when a
component puts `text-accent` on an accent tint (use `text-accent-ink`), and
checks that the dark ink and hover are the dark accent as before.

## Where the choice is kept

The accent colour is a preference of this computer, so OmniLink keeps it in its
state (`state.json` in OmniLink's folder, mode 0600), not in the profile: a
profile shared or restored on another computer does not change it. The
desktop app's window and the LAN web UI (a router's web page) read it from
OmniLink, so they show the same colour. A change made in one window shows in
every other open window on its next status poll, within about 2 seconds (a
hidden browser tab may wait until it is shown again).

Each browser or window also caches the colour, only to paint it before
OmniLink first answers, so the page does not flash the default.

The first time a window of this version starts, a colour chosen earlier in
that browser (older versions kept it only there) is handed to OmniLink once,
if OmniLink has none yet. If OmniLink already has one, OmniLink's wins and the
browser's old choice is dropped.

Not affected: the tray or menu-bar icon and menu, and the native parts of the
window (title bar, system dialogs) follow the operating system, not the
accent colour. The phone apps have their own appearance.

Light, dark or system stays a choice of each browser or window: a phone
using the LAN web UI can follow its own dark mode while the computer stays
light.

From the command line and for AI agents:

```bash
omnilink settings show                 # "accent": "mist", "accent_chosen": false
omnilink settings set --accent sage --dry-run
omnilink settings set --accent sage    # mist, sage, mint, clay or mono
```

MCP: `get_settings` and `set_settings` with `accent`. API: `accent` in
`GET /v1/status` and GET/PUT/PATCH `/v1/settings` ([api.md](api.md)).

## Desktop layout

The title bar shows connection state and the blue double-loop mark. Click
the mark to return home. The navigation rail collapses to icons in narrow
windows. More keeps the full tool list available. Cmd/Ctrl+K opens the
command palette and Cmd/Ctrl+1 through 4 keep their original destinations.

Home shows the current exit and separate live upload and download graphs.
The connection card pauses or resumes routing using direct mode, keeping
local ports available. Stop shuts down the core. System proxy and enhanced
mode have independent controls. The core card lists the configured Codex
port when enabled. Below the summaries are online apps, policy groups,
LAN settings, traffic, the fastest lines and network diagnostics.
The tray on Windows and Linux uses grey for off, blue for system proxy and
purple for enhanced mode. The macOS template follows the menu bar theme.

The interface typeface is **MiSans** (a subset is bundled with the app),
with Simplified-Chinese-first system fallbacks, replacing the earlier
Traditional-Chinese-first stack on Windows.
