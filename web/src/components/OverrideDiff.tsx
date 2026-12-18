import { AlertTriangle, ArrowRight, ShieldAlert } from "lucide-react";
import { type ReactNode } from "react";
import {
  type OverrideDiff,
  type OverrideWarning,
} from "../api";
import { useT, type Key, type T } from "../i18n";

// ---- Diff ----

const warnTone = (code: string) => (code === "override.insecure" || code === "override.via_plaintext" ? "text-bad" : "text-warn");

function warnLabel(w: OverrideWarning, t: T): string {
  const key = `ovr.warn.${w.code.replace(/^override\./, "")}` as Key;
  const s = t(key, { node: w.node ?? "" });
  return s === key ? w.code : s;
}

export function WarningLine({ w }: { w: OverrideWarning }) {
  const { t } = useT();
  return (
    <li className={`flex items-start gap-1.5 ${warnTone(w.code)}`} data-warning={w.code}>
      {w.code === "override.insecure" || w.code === "override.via_plaintext" ? <ShieldAlert size={12} className="mt-0.5 shrink-0" /> : <AlertTriangle size={12} className="mt-0.5 shrink-0" />}
      <span className="min-w-0 break-words">
        {warnLabel(w, t)}
        {w.node && w.code !== "override.insecure" ? ` (${w.node})` : ""}
        <span className="ml-1 font-mono text-[12px] text-muted">{w.text}</span>
      </span>
    </li>
  );
}

function DiffSection({ title, children }: { title: string; children: ReactNode }) {
  return (
    <div className="space-y-1">
      <div className="label">{title}</div>
      <ul className="space-y-0.5 text-[13px]">{children}</ul>
    </div>
  );
}

export const Mono = ({ children, className = "" }: { children: ReactNode; className?: string }) => <span className={`selectable break-all font-mono text-[12.5px] ${className}`}>{children}</span>;

// securityChange: the change turns certificate checks off or sends
// credentials unencrypted through another node.
export function securityChange(d: OverrideDiff): boolean {
  return !!d.insecure?.length || !!d.warnings?.some((w) => w.code === "override.via_plaintext");
}

// OverrideDiffView shows what a change does: security changes first (red),
// then nodes, groups and rules, then warnings.
export function OverrideDiffView({ diff, skipped }: { diff: OverrideDiff; skipped?: { item: string; reason: string }[] }) {
  const { t } = useT();
  const n = diff.nodes ?? {};
  const g = diff.groups ?? {};
  const r = diff.rules ?? {};
  const warnings = diff.warnings ?? [];
  const security = warnings.filter((w) => w.code === "override.via_plaintext");
  const other = warnings.filter((w) => w.code !== "override.via_plaintext" && w.code !== "override.insecure");
  const nothing =
    !n.added?.length && !n.removed?.length && !n.changed?.length && !g.added?.length && !g.removed?.length && !g.members?.length && !r.added?.length && !r.removed?.length && !r.moved?.length;
  return (
    <div className="space-y-3" data-diff>
      {(!!diff.insecure?.length || security.length > 0) && (
        <div className="rounded-lg border border-bad/40 bg-bad/[0.06] p-3 text-[13px] text-bad" role="alert" data-security>
          <div className="flex items-center gap-1.5 font-medium">
            <ShieldAlert size={13} /> {t("ovr.security")}
          </div>
          {!!diff.insecure?.length && <div className="mt-1 break-words">{t("ovr.insecure", { nodes: diff.insecure.join(", ") })}</div>}
          {security.map((w, i) => (
            <div key={i} className="mt-1 break-words">
              {warnLabel(w, t)}
              {w.node ? ` (${w.node})` : ""} <span className="font-mono text-[12px] opacity-80">{w.text}</span>
            </div>
          ))}
        </div>
      )}
      {nothing && <div className="text-[13px] text-muted">{t("ovr.noChange")}</div>}
      {(!!n.added?.length || !!n.removed?.length || !!n.changed?.length) && (
        <DiffSection title={t("ovr.diff.nodes")}>
          {n.added?.map((x) => (
            <li key={`a${x}`} className="text-good">
              + {x}
            </li>
          ))}
          {n.removed?.map((x) => (
            <li key={`r${x}`} className="text-muted line-through decoration-muted/60">
              {x}
            </li>
          ))}
          {n.changed?.map((c, i) => (
            <li key={`c${i}`} className="flex min-w-0 flex-wrap items-center gap-x-1.5">
              <span className="font-medium">{c.name}</span>
              <Mono className="text-muted">{c.field}</Mono>
              <Mono className="text-muted line-through decoration-muted/60">{c.from || "—"}</Mono>
              <ArrowRight size={11} className="shrink-0 text-muted" />
              <Mono className={c.field === "tls.insecure" && c.to === "true" ? "text-bad" : ""}>{c.to || "—"}</Mono>
            </li>
          ))}
        </DiffSection>
      )}
      {(!!g.added?.length || !!g.removed?.length || !!g.members?.length) && (
        <DiffSection title={t("ovr.diff.groups")}>
          {g.added?.map((x) => (
            <li key={`a${x}`} className="text-good">
              + {x}
            </li>
          ))}
          {g.removed?.map((x) => (
            <li key={`r${x}`} className="text-muted line-through decoration-muted/60">
              {x}
            </li>
          ))}
          {g.members?.map((m) => (
            <li key={`m${m.group}`} className="min-w-0">
              <span className="font-medium">{m.group}</span>
              {!!m.added?.length && <span className="text-good"> + {m.added.join(", ")}</span>}
              {!!m.removed?.length && <span className="text-muted line-through decoration-muted/60"> {m.removed.join(", ")}</span>}
              {!!m.order_to?.length && (
                <div className="break-words text-muted">
                  {t("ovr.diff.order")}: <span className="line-through decoration-muted/60">{(m.order_from ?? []).join(", ")}</span> → <span className="text-fg">{m.order_to.join(", ")}</span>
                </div>
              )}
            </li>
          ))}
        </DiffSection>
      )}
      {(!!r.added?.length || !!r.removed?.length || !!r.moved?.length) && (
        <DiffSection title={t("ovr.diff.rules")}>
          {r.added?.map((x, i) => (
            <li key={`a${i}`} className="flex min-w-0 items-baseline gap-2">
              <span className="w-10 shrink-0 text-right font-mono text-[12px] tabular-nums text-muted">#{x.at}</span>
              <Mono className="text-good">+ {x.line}</Mono>
            </li>
          ))}
          {r.removed?.map((x, i) => (
            <li key={`r${i}`} className="flex min-w-0 items-baseline gap-2">
              <span className="w-10 shrink-0" />
              <Mono className="text-muted line-through decoration-muted/60">{x}</Mono>
            </li>
          ))}
          {r.moved?.map((x, i) => (
            <li key={`m${i}`} className="flex min-w-0 items-baseline gap-2">
              <span className="w-10 shrink-0 text-right font-mono text-[12px] tabular-nums text-muted">#{x.to}</span>
              <Mono>{x.line}</Mono>
              <span className="shrink-0 text-[12px] text-muted">{t("ovr.diff.moved", { from: x.from, to: x.to })}</span>
            </li>
          ))}
        </DiffSection>
      )}
      {other.length > 0 && (
        <DiffSection title={t("ovr.diff.warnings")}>
          {other.map((w, i) => (
            <WarningLine key={i} w={w} />
          ))}
        </DiffSection>
      )}
      {!!skipped?.length && (
        <DiffSection title={t("ovr.cvr.skipped")}>
          {skipped.map((s, i) => (
            <li key={i} className="break-words text-warn">
              {t("imp.skipped", s)}
            </li>
          ))}
        </DiffSection>
      )}
    </div>
  );
}
