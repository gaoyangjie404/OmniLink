import { useEffect, useMemo, useState } from "react";
import { Check, ChevronDown } from "lucide-react";
import type { Temporary } from "../api";
import { useApp } from "../state";
import { useT } from "../i18n";
import { usePrivacy } from "../privacy";
import { placeOf } from "../region";
import { mainGroup } from "../simple";
import { Flag } from "./Flag";
import { DurationChoice, temporaryFor, type Duration } from "./Duration";
import { usePopover } from "./filters";

export interface Country {
  code: string;
  place: string;
  nodes: number;
}

export interface Line {
  name: string;
  label: string; // nickname or name
  code: string;
  ms?: number;
}

export interface RouteSeg {
  value: string;
  label: string;
  active?: (route: string) => boolean;
  disabled?: boolean;
}

// RouteControl: a row of choices (by default: follow the home page /
// fastest / one country or line / direct). The country button opens a menu
// of countries, then lines; extras go at the top of that menu. With
// onTemporary the menu starts with how long the choice lasts (for good by
// default, or temporarily) and lists every choice that can be temporary;
// the buttons in the row are always for good.
export function RouteControl({
  route,
  countries,
  lines,
  onChange,
  onTemporary,
  noTemporary = [],
  before,
  after,
  extras = [],
  hideMenu,
  wrap,
}: {
  route: string;
  countries: Country[];
  lines: Line[];
  onChange: (via: string) => void;
  // onTemporary takes a choice made with a temporary duration.
  onTemporary?: (via: string, tmp: Temporary) => void;
  // Choices that cannot be temporary ("off", "follow"): left out of the
  // menu while a temporary duration is picked.
  noTemporary?: string[];
  before?: RouteSeg[];
  after?: RouteSeg[];
  extras?: { value: string; label: string }[];
  hideMenu?: boolean;
  // wrap lets the choices flow onto a second row in a narrow panel.
  wrap?: boolean;
}) {
  const { t } = useT();
  const pv = usePrivacy();
  const p = usePopover();
  const [dur, setDur] = useState<Duration>("always");
  // Every opening starts at "for good".
  useEffect(() => {
    if (p.open) setDur("always");
  }, [p.open]);
  const temp = dur !== "always" && !!onTemporary;
  const head = before ?? [
    { value: "follow", label: t("apps.follow"), active: (r: string) => r === "follow" || r === "proxy" },
    { value: "auto", label: t("apps.fastest"), disabled: countries.length === 0 },
  ];
  const tail = after ?? [{ value: "direct", label: t("apps.direct") }];
  const isCountry = /^[A-Z]{2}$/.test(route);
  const picked = countries.find((c) => c.code === route);
  const line = route.startsWith("node:") ? lines.find((l) => `node:${l.name}` === route) : undefined;
  const extra = extras.find((x) => x.value === route);
  const seg = (active: boolean) =>
    `flex h-7 items-center gap-1.5 whitespace-nowrap rounded-md px-3 text-[14px] font-medium transition-all ${active ? "bg-panel text-fg shadow-sm" : "text-muted hover:text-fg"}`;
  const button = (s: RouteSeg) => (
    <button key={s.value} className={seg(s.active ? s.active(route) : route === s.value)} onClick={() => onChange(s.value)} disabled={s.disabled}>
      {s.label}
    </button>
  );
  const pick = (via: string) => {
    p.close(false);
    if (temp) onTemporary!(via, temporaryFor(dur));
    else onChange(via);
  };
  // With a temporary duration a choice that is already in force is still
  // a change (it becomes temporary), so no check marks then.
  const on = (via: string) => !temp && route === via;
  const item = "flex w-full items-center gap-2.5 rounded-md px-3 py-2 text-left text-[14px] hover:bg-fg/[0.05] focus:bg-fg/[0.05] focus:outline-none";
  const segItems = temp ? [...head, ...tail].filter((s) => !s.disabled && !noTemporary.includes(s.value)) : [];
  const extraItems = temp ? extras.filter((x) => !noTemporary.includes(x.value)) : extras;
  return (
    <div ref={p.wrapRef} onBlur={p.onBlur} className={`relative inline-flex rounded-lg bg-fg/[0.06] p-0.5 ${wrap ? "max-w-full flex-wrap" : "shrink-0"}`}>
      {head.map(button)}
      {!hideMenu && (
        <button
          ref={p.buttonRef}
          className={seg(isCountry || !!line || !!extra)}
          onClick={p.toggle}
          aria-haspopup="menu"
          aria-expanded={p.open}
          disabled={lines.length === 0 && extras.length === 0 && !onTemporary}
        >
          {isCountry && !pv.privacy && <Flag code={route} size={14} />}
          {line && !pv.privacy && <Flag code={line.code} size={14} />}
          <span className="max-w-[9rem] truncate">{extra ? pv.name(extra.label) : line ? pv.name(line.label) : isCountry ? (pv.privacy ? "••••" : picked?.place ?? route) : t("apps.country")}</span>
          <ChevronDown size={12} />
        </button>
      )}
      {tail.map(button)}
      {p.open && (
        <div
          ref={p.panelRef}
          role="menu"
          className="card fixed z-40 w-72 overflow-y-auto p-1 text-left shadow-lg"
          style={p.pos}
          onKeyDown={(e) => {
            p.onKeyDown(e);
            if (e.key !== "ArrowDown" && e.key !== "ArrowUp") return;
            e.preventDefault();
            const items = [...(p.panelRef.current?.querySelectorAll<HTMLElement>("[role=menuitem]") ?? [])];
            const i = items.indexOf(document.activeElement as HTMLElement);
            items[(i + (e.key === "ArrowDown" ? 1 : items.length - 1)) % items.length]?.focus();
          }}
        >
          {onTemporary && <DurationChoice value={dur} onChange={setDur} />}
          {temp && segItems.length > 0 && <div className="px-3 pb-1 pt-2 text-[13px] text-muted">{t("dur.pick")}</div>}
          {segItems.map((s) => (
            <button key={s.value} role="menuitem" onClick={() => pick(s.value)} className={item}>
              <span className="flex-1 truncate">{s.label}</span>
            </button>
          ))}
          {extraItems.map((x) => (
            <button key={x.value} role="menuitem" onClick={() => pick(x.value)} className={item}>
              <span className="flex-1 truncate">{pv.name(x.label)}</span>
              {on(x.value) && <Check size={13} className="text-accent" />}
            </button>
          ))}
          {countries.length > 0 && (
            <div className={`px-3 pb-1 pt-2 text-[13px] text-muted ${extraItems.length || segItems.length ? "mt-1 border-t border-line/70 pt-2.5" : ""}`}>
              {temp ? t("apps.pickCountryFor") : t("apps.pickCountry")}
            </div>
          )}
          {countries.map((c) => (
            <button key={c.code} role="menuitem" onClick={() => pick(c.code)} className={item}>
              <Flag code={c.code} size={16} />
              <span className="flex-1 truncate">{pv.privacy ? "••••" : c.place}</span>
              <span className="text-[13px] text-muted">{t("apps.nodes", { n: c.nodes })}</span>
              {on(c.code) && <Check size={13} className="text-accent" />}
            </button>
          ))}
          {lines.length > 0 && (
            <div className="mt-1 border-t border-line/70 px-3 pb-1 pt-2.5 text-[13px] text-muted">{temp ? t("apps.pickLineFor") : t("apps.pickLine")}</div>
          )}
          {lines.map((l) => (
            <button key={l.name} role="menuitem" onClick={() => pick(`node:${l.name}`)} className={item} title={pv.name(l.name)}>
              <Flag code={l.code} size={16} />
              <span className="flex-1 truncate">{pv.name(l.label)}</span>
              {l.ms ? <span className="text-[13px] tabular-nums text-muted">{l.ms} ms</span> : null}
              {on(`node:${l.name}`) && <Check size={13} className="text-accent" />}
            </button>
          ))}
        </div>
      )}
    </div>
  );
}

// useRouteChoices: the countries (measured exit) and lines of the main
// group, for RouteControl.
export function useRouteChoices() {
  const { status, regions, delays } = useApp();
  const { lang } = useT();
  const group = mainGroup(status);
  const countries = useMemo(() => {
    const n = new Map<string, number>();
    for (const m of group?.members ?? []) {
      const c = regions[m]?.country?.toUpperCase();
      if (c) n.set(c, (n.get(c) ?? 0) + 1);
    }
    return [...n.entries()]
      .map(([code, nodes]) => ({ code, nodes, place: placeOf(code, lang, code).place }))
      .sort((a, b) => b.nodes - a.nodes);
  }, [group, regions, lang]);
  const lines = useMemo(
    () =>
      (group?.members ?? [])
        .filter((m) => m !== "DIRECT" && m !== "REJECT" && !status?.groups?.some((g) => g.name === m))
        .map((m) => {
          const p = placeOf(m, lang, regions[m]?.country, regions[m]?.city);
          return { name: m, label: status?.nicknames?.[m] || p.label, code: p.code, ms: delays[m]?.ms };
        }),
    [group, status, regions, delays, lang],
  );
  return { countries, lines };
}
