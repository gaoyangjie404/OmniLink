# Privacy policy

OmniLink for macOS, Windows, Linux, iOS and Android. Last updated: December 3, 2026.

**Short version:** OmniLink collects nothing about you. It has no account, no analytics, no ads and no tracking, and it sends nothing to us. It sends your traffic through the servers you choose, and you can read every line of its source code.

## What OmniLink keeps, and where

Everything OmniLink uses stays on your device, in its own data folder (on iPhone and iPad, the app's App Group container). That covers:

- your profile: lines (proxy servers, with their addresses and passwords), subscriptions, groups, rules and settings;
- recent requests (which app or site, which rule and line), for the Requests page: at most the last 1,000, in memory while OmniLink runs;
- latency results, data usage counts, the exit location of each line, and the results of service checks;
- on iPhone and iPad, a small summary for the widgets: on or off, the line and the mode.

Files that hold passwords are readable only by OmniLink. Nothing here is uploaded anywhere. On a phone, deleting the app deletes it all; on a computer, so does deleting its data folder.

## What OmniLink sends, and to whom

OmniLink connects only where your setup tells it to:

- **Your traffic** goes to the line you chose, or directly, as your rules decide. The operators of those servers can see the traffic you send through them, as with any proxy or VPN. Choose operators you trust.
- **Subscriptions** are downloaded from the addresses you added, when you add or update them.
- **Speed tests** fetch a small test page through each line (by default `https://www.gstatic.com/generate_204`, or the address set in your profile).
- **Exit location:** after it starts, OmniLink asks a public IP service through each line where that line's traffic leaves the internet (`ipinfo.io`, else `api.ip.sb` or Cloudflare's trace page). Those services see the line's address, not yours.
- **Rule lists and modules** you add are downloaded from their addresses.
- **Updates (desktop only):** the desktop app checks GitHub for a new version. The phone apps do not; the App Store updates them.

None of these requests carry an identifier for you or your device.

## Service checks

When you ask OmniLink (desktop only) to check which services work through your lines, it visits those services through the lines you chose: by default Netflix, Disney+, YouTube, OpenAI (ChatGPT), Anthropic (Claude) and Google (Gemini), each through the line being checked, directly, not through your rules or on your open connections. Nothing runs on its own: not when OmniLink starts, not after a subscription update.

- The services see the line's address and a plain browser-like request. Nothing of yours goes with it: no cookies, accounts, sign-ins or history; cookies they send back are dropped.
- The results (per line and service: works or not, the region, when) stay on your device in `unlock.json`, readable only by OmniLink. A diagnostics report counts them, without line names or regions.
- **Updating the list of services** (`omnilink unlock update`) downloads it directly from its address, by default this project's file on GitHub, like updating a rule list. A downloaded list can only make OmniLink visit `https` addresses with plain requests, within fixed limits ([service checks](service-checks.md)).

## What we receive

Nothing. We run no servers that OmniLink talks to, and we get no usage data or crash reports from it. If you send us a bug report or email, we see only what you choose to send.

## Children

OmniLink is not directed at children and collects no data from anyone.

## Changes

If this policy changes, the new version will be published at this address with a new date. Earlier versions stay in the repository's history.

## Contact

Open an issue at <https://github.com/chenhg5/linker/issues>.
