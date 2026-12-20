import { createContext, useCallback, useContext, useEffect, useMemo, useState, type ReactNode } from "react";
import { api } from "./api";
import { useApp } from "./state";

// Privacy mode: screenshot masking. The switch lives in the daemon
// settings (status.privacy_mode), so every window and the MCP server
// agree; this context only mirrors it and provides the masking
// helpers every page renders through. Latency, traffic, switches,
// core type and plan expiry stay readable — only names, domains, IPs
// and links are masked.

export function maskName(s: string): string {
  if (!s) return s;
  const fields = s.trim().split(/\s+/);
  const last = fields[fields.length - 1];
  if (fields.length > 1 && /^\d+$/.test(last)) return `•••••• ${last}`;
  return "••••••";
}

const ipv4 = /^\d{1,3}(?:\.\d{1,3}){3}$/;

export function maskIP(s: string): string {
  if (!s) return s;
  return s.includes(":") ? "••••:••••:••••::••••" : "•••.•••.•••.•••";
}

// maskHost keeps the suffix: chatgpt.com -> ••••••.com. IPs get
// fixed-length dots so their length does not leak.
export function maskHost(s: string): string {
  if (!s) return s;
  const host = s.replace(/^\[|\]$/g, "");
  if (ipv4.test(host) || (host.includes(":") && !host.includes("."))) return maskIP(host);
  const i = host.lastIndexOf(".");
  if (i > 0 && i < host.length - 1) return `••••••${host.slice(i)}`;
  return "••••••";
}

export function maskURL(s: string): string {
  if (!s) return s;
  const i = s.indexOf("://");
  if (i < 0) return maskHost(s);
  const rest = s.slice(i + 3);
  const j = rest.search(/[/?#]/);
  let host = j < 0 ? rest : rest.slice(0, j);
  const tail = j < 0 ? "" : rest.slice(j);
  const at = host.lastIndexOf("@");
  if (at >= 0) host = host.slice(at + 1);
  let out = `${s.slice(0, i + 3)}${maskHost(host)}`;
  if (tail) out += tail.includes("?") ? `${tail.slice(0, tail.indexOf("?") + 1)}•••` : "/…";
  return out;
}

const urlRe = /\b[a-z][a-z0-9+.-]*:\/\/[^\s"'<>]+/gi;
const ipv4Re = /\b(?:\d{1,3}\.){3}\d{1,3}\b/g;
const domainRe =
  /\b(?:[a-z0-9](?:[a-z0-9-]*[a-z0-9])?\.)+(?:com|net|org|io|cn|co|me|tv|cc|xyz|top|site|online|app|dev|ai|so|gg|sh|jp|hk|tw|us|uk|de|fr|nl|sg|kr|info|biz|pro|cloud|link|live|fun|vip|club|work|world|today|page|run|one|icu|monster|rest|quest|bond|cfd|sbs|lat|digital|network|systems|technology|services|solutions|company|group|global|host|zone|website|space|store|tech|mobi|name|museum|travel|jobs|tel|asia|gov|edu|mil|int|arpa|onion|local|lan|internal|home)\b/gi;

// maskText masks IPs, URLs and domains inside free text (log lines,
// rule text, error messages), plus any known names given.
export function maskText(s: string, names?: string[]): string {
  if (!s) return s;
  let out = s
    .replace(urlRe, (m) => maskURL(m))
    .replace(ipv4Re, "•••.•••.•••.•••")
    .replace(domainRe, (m) => maskHost(m));
  if (names) {
    for (const n of [...names].sort((a, b) => b.length - a.length)) {
      if (n.length >= 2 && out.includes(n)) out = out.split(n).join(maskName(n));
    }
  }
  return out;
}

type Privacy = {
  privacy: boolean;
  setPrivacy: (on: boolean) => void;
  toggle: () => void;
  // Bound helpers: identity while privacy is off.
  name: (s: string) => string;
  host: (s: string) => string;
  ip: (s: string) => string;
  url: (s: string) => string;
  text: (s: string, names?: string[]) => string;
};

const Ctx = createContext<Privacy>({
  privacy: false,
  setPrivacy: () => undefined,
  toggle: () => undefined,
  name: (s) => s,
  host: (s) => s,
  ip: (s) => s,
  url: (s) => s,
  text: (s) => s,
});

export function PrivacyProvider({ children }: { children: ReactNode }) {
  const { status, refresh } = useApp();
  // Optimistic override until the next status poll confirms.
  const [override, setOverride] = useState<boolean | null>(null);
  const privacy = override ?? status?.privacy_mode ?? false;
  useEffect(() => {
    if (override !== null && status?.privacy_mode === override) setOverride(null);
  }, [override, status?.privacy_mode]);
  const setPrivacy = useCallback(
    (on: boolean) => {
      setOverride(on);
      api
        .patchSettings({ privacy_mode: on })
        .then(refresh)
        .catch(() => setOverride(null));
    },
    [refresh],
  );
  const value = useMemo<Privacy>(
    () => ({
      privacy,
      setPrivacy,
      toggle: () => setPrivacy(!privacy),
      name: privacy ? maskName : (s) => s,
      host: privacy ? maskHost : (s) => s,
      ip: privacy ? maskIP : (s) => s,
      url: privacy ? maskURL : (s) => s,
      text: privacy ? maskText : (s) => s,
    }),
    [privacy, setPrivacy],
  );
  return <Ctx.Provider value={value}>{children}</Ctx.Provider>;
}

export function usePrivacy(): Privacy {
  return useContext(Ctx);
}
