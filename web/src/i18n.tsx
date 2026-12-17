import { createContext, useCallback, useContext, useEffect, useRef, useState, type ReactNode } from "react";

import { en, type Key } from "./i18n/en";

export type { Key } from "./i18n/en";

export type Lang = "en" | "zh" | "zh-TW";
export type LangPref = "system" | Lang;
type Dictionary = { lang: Lang; words: Record<Key, string> };

// Load only the selected translation; English is the built-in fallback.
async function dictionaryFor(pref: LangPref): Promise<Dictionary> {
  const lang = resolve(pref);
  try {
    if (lang === "zh") return { lang, words: (await import("./i18n/zh-CN")).zh };
    if (lang === "zh-TW") return { lang, words: (await import("./i18n/zh-TW")).zhTW };
  } catch {
    // A stale WebView can still open if its translation chunk has changed.
  }
  return { lang: "en", words: en };
}

export async function prepareI18n() {
  const pref = savedPref();
  return { pref, ...(await dictionaryFor(pref)) };
}

// isZh: either Chinese.
export const isZh = (lang: Lang) => lang !== "en";

// dateLocale is the locale dates and times are formatted in.
export const dateLocale = (lang: Lang) => (lang === "zh-TW" ? "zh-TW" : lang === "zh" ? "zh-CN" : "en-US");

// systemLang maps the browser's languages to one of ours: Traditional
// Chinese for Taiwan, Hong Kong, Macau and zh-Hant, Simplified for other
// Chinese, English otherwise. The first Chinese or English entry decides.
// The desktop app's tray and notifications use the same rule
// (internal/i18n.Detect).
export function systemLang(tags: readonly string[]): Lang {
  for (const raw of tags) {
    const tag = raw.toLowerCase().replace(/_/g, "-");
    if (tag === "en" || tag.startsWith("en-")) return "en";
    if (tag !== "zh" && !tag.startsWith("zh-")) continue;
    return tag.split("-").slice(1).some((p) => ["hant", "tw", "hk", "mo"].includes(p)) ? "zh-TW" : "zh";
  }
  return "en";
}

function savedPref(): LangPref {
  try {
    const saved = localStorage.getItem("linker.lang");
    if (saved === "en" || saved === "zh" || saved === "zh-TW") return saved;
  } catch {
    // storage unavailable
  }
  return "system";
}

function resolve(p: LangPref): Lang {
  if (p !== "system") return p;
  return systemLang(navigator.languages?.length ? navigator.languages : [navigator.language]);
}

export type T = (key: Key, vars?: Record<string, string | number>) => string;

// format fills {name} with vars. English counts use
// {name, plural, one {# line} other {# lines}}: "one" when the value is 1,
// "other" otherwise, with # standing for the number. Chinese needs none.
export function format(s: string, vars?: Record<string, string | number>): string {
  if (!vars) return s;
  let out = "";
  for (let i = 0; i < s.length; ) {
    const m = /^\{(\w+), plural,/.exec(s.slice(i));
    if (!m) {
      out += s[i++];
      continue;
    }
    // Read the {...} branches up to the closing brace of the whole form.
    let j = i + m[0].length;
    const forms: Record<string, string> = {};
    for (;;) {
      while (s[j] === " ") j++;
      if (s[j] === "}") break;
      const sel = /^(\w+)\s*\{/.exec(s.slice(j));
      if (!sel) return s; // malformed: show it as written
      j += sel[0].length;
      let depth = 1;
      const from = j;
      while (j < s.length && depth > 0) {
        if (s[j] === "{") depth++;
        else if (s[j] === "}") depth--;
        j++;
      }
      forms[sel[1]] = s.slice(from, j - 1);
    }
    const n = vars[m[1]];
    const form = (Number(n) === 1 ? forms.one : undefined) ?? forms.other ?? "";
    out += form.split("#").join(String(n));
    i = j + 1;
  }
  for (const [k, v] of Object.entries(vars)) out = out.split(`{${k}}`).join(String(v));
  return out;
}

const Ctx = createContext<{ lang: Lang; t: T; pref: LangPref; setPref: (p: LangPref) => void }>({
  lang: "en",
  t: (k) => k,
  pref: "system",
  setPref: () => {},
});

// Language follows the system unless chosen in Settings (remembered on this device).
export function I18nProvider({ children, initial }: { children: ReactNode; initial: Dictionary & { pref: LangPref } }) {
  const [{ pref, lang, words }, setLanguage] = useState(initial);
  const request = useRef(0);
  useEffect(() => {
    document.documentElement.lang = lang === "zh" ? "zh-CN" : lang;
  }, [lang]);
  const t = useCallback<T>(
    (key, vars) => {
      return format(words[key] ?? en[key] ?? key, vars);
    },
    [words],
  );
  const setPref = useCallback((p: LangPref) => {
    try {
      if (p === "system") localStorage.removeItem("linker.lang");
      else localStorage.setItem("linker.lang", p);
    } catch {
      // storage unavailable
    }
    const id = ++request.current;
    void dictionaryFor(p).then((dict) => {
      if (request.current === id) setLanguage({ pref: p, ...dict });
    });
  }, []);
  return <Ctx.Provider value={{ lang, t, pref, setPref }}>{children}</Ctx.Provider>;
}

export const useT = () => useContext(Ctx);
