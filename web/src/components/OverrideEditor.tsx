import { Loader2, Plus, Trash2, X } from "lucide-react";
import { useEffect, useMemo, useState, type ReactNode } from "react";
import {
  api,
  type GroupDef,
  type MemberOps,
  type NodeInfo,
  type NodePatch,
  type Override,
  type OverrideChange,
  type ProxyEntry,
  type Rule,
  type RuleTypes,
} from "../api";
import { useT, type Key } from "../i18n";
import { useApp } from "../state";
import { toYAML } from "../yaml";
import { RuleForm, type RuleCheck } from "./RuleEditor";
import { Modal, Segmented, Switch, useToast } from "./ui";

import { Mono, OverrideDiffView } from "./OverrideDiff";
import { on, SCOPE_ALL, subScope } from "./overrideScope";
import { useUndoToast } from "./useOverrideUndoToast";

// ---- Small editors ----

// NameList edits a list of names (members, groups) as tags; options are
// the names to pick from (others can be typed into the list's own field).
function NameList({ label, values, options, onChange }: { label: string; values: string[]; options: string[]; onChange: (v: string[]) => void }) {
  const { t } = useT();
  const left = options.filter((o) => !values.includes(o));
  return (
    <div className="flex min-w-0 flex-wrap items-center gap-1.5">
      <span className="w-24 shrink-0 text-[13px] text-muted">{label}</span>
      {values.map((v) => (
        <button
          key={v}
          type="button"
          className="flex h-6 max-w-[14rem] items-center gap-1 rounded-full bg-accent/[0.12] pl-2.5 pr-1.5 text-[13px] hover:bg-accent/20"
          onClick={() => onChange(values.filter((x) => x !== v))}
          title={v}
          aria-label={t("ovr.removeName", { name: v })}
        >
          <span className="truncate">{v}</span>
          <X size={12} className="shrink-0 text-muted" />
        </button>
      ))}
      <select
        className="field h-7 w-36 px-2 text-[13px]"
        value=""
        aria-label={t("ovr.addTo", { list: label })}
        onChange={(e) => e.target.value && onChange([...values, e.target.value])}
      >
        <option value="">{t("ovr.add")}</option>
        {left.map((o) => (
          <option key={o}>{o}</option>
        ))}
      </select>
    </div>
  );
}

function Section({ title, hint, children, action }: { title: string; hint?: string; children: ReactNode; action?: ReactNode }) {
  return (
    <section className="space-y-2">
      <div className="flex items-end justify-between gap-3">
        <div className="min-w-0">
          <div className="text-[14px] font-medium">{title}</div>
          {hint && <div className="text-[13px] text-muted">{hint}</div>}
        </div>
        {action}
      </div>
      {children}
    </section>
  );
}

const addButton = (label: string, onClick: () => void, disabled?: boolean) => (
  <button type="button" className="btn-ghost h-7 shrink-0 px-2.5 text-[13px]" onClick={onClick} disabled={disabled}>
    <Plus size={12} /> {label}
  </button>
);

// jsRegex reads a Go regular expression well enough to count matches
// here; the daemon checks it for real.
function jsRegex(p: string): RegExp | undefined {
  let flags = "";
  let src = p;
  if (src.startsWith("(?i)")) (flags = "i"), (src = src.slice(4));
  try {
    return new RegExp(src, flags);
  } catch {
    return undefined;
  }
}

function MatchCount({ pattern, names }: { pattern: string; names: string[] }) {
  const { t } = useT();
  if (!pattern) return null;
  const re = jsRegex(pattern);
  if (!re) return <span className="shrink-0 text-[13px] text-bad">{t("ovr.badPattern")}</span>;
  const n = names.filter((x) => re.test(x)).length;
  return (
    <span className={`shrink-0 text-[13px] tabular-nums ${n ? "text-muted" : "text-warn"}`} data-matches={n}>
      {t("ovr.matches", { n })}
    </span>
  );
}

// ---- The override as edited ----

const list = <X,>(xs?: X[]) => (xs && xs.length ? xs : undefined);
const dict = <X,>(m?: Record<string, X>) => (m && Object.keys(m).length ? m : undefined);

// clean drops empty parts, so the override is sent (and shown) as written.
export function clean(o: Override): Override {
  const n = o.nodes;
  const g = o.groups;
  const r = o.rules;
  const members = g?.members
    ? Object.fromEntries(
        Object.entries(g.members)
          .map(([k, m]) => [k, { prepend: list(m.prepend), append: list(m.append), delete: list(m.delete) }] as [string, MemberOps])
          .filter(([, m]) => m.prepend || m.append || m.delete),
      )
    : undefined;
  const nodes = n && { remove: list(n.remove?.filter(Boolean)), patch: list(n.patch), add: list(n.add), via: dict(Object.fromEntries(Object.entries(n.via ?? {}).filter(([, v]) => v))) };
  const groups = g && { prepend: list(g.prepend), append: list(g.append), delete: list(g.delete), members: dict(members) };
  const rules = r && { prepend: list(r.prepend), append: list(r.append), delete: list(r.delete) };
  const some = (x?: object) => (x && Object.values(x).some((v) => v !== undefined) ? x : undefined);
  return {
    name: o.name.trim(),
    scope: o.scope,
    ...(o.enabled === false ? { enabled: false } : {}),
    ...(some(nodes) ? { nodes } : {}),
    ...(some(groups) ? { groups } : {}),
    ...(some(rules) ? { rules } : {}),
  } as Override;
}

// entryName is the name of a node an override adds: its name, or the
// share link's #fragment.
function entryName(e: ProxyEntry): string {
  if (e.name) return e.name;
  const i = e.uri?.indexOf("#") ?? -1;
  if (!e.uri || i < 0) return "";
  try {
    return decodeURIComponent(e.uri.slice(i + 1));
  } catch {
    return e.uri.slice(i + 1);
  }
}

const boolFields = ["tls.insecure", "zero_rtt"];
const intFields = ["up_mbps", "down_mbps", "min_idle_session"];
const listFields = ["tls.alpn", "ports"];

function FieldInput({ field, value, onChange }: { field: string; value: unknown; onChange: (v: unknown) => void }) {
  const { t } = useT();
  if (boolFields.includes(field)) return <Switch label={field} on={value === true} onChange={onChange} />;
  if (intFields.includes(field))
    return <input type="number" min={0} className="field w-32" aria-label={field} value={typeof value === "number" ? value : ""} onChange={(e) => onChange(e.target.value === "" ? 0 : Number(e.target.value))} />;
  if (listFields.includes(field))
    return (
      <input
        className="field min-w-0 flex-1 font-mono text-[13px]"
        aria-label={field}
        placeholder={t("ovr.commaList")}
        value={Array.isArray(value) ? value.join(", ") : ""}
        onChange={(e) => onChange(e.target.value.split(",").map((s) => s.trim()).filter(Boolean))}
      />
    );
  if (field === "transport.headers") {
    const m = (value && typeof value === "object" ? value : {}) as Record<string, string>;
    return (
      <textarea
        className="field h-16 min-w-0 flex-1 resize-none py-1.5 font-mono text-[13px]"
        aria-label={field}
        placeholder="Header: value"
        defaultValue={Object.entries(m)
          .map(([k, v]) => `${k}: ${v}`)
          .join("\n")}
        onChange={(e) =>
          onChange(
            Object.fromEntries(
              e.target.value
                .split("\n")
                .map((l) => l.split(/:(.*)/s).map((s) => s.trim()))
                .filter(([k]) => k),
            ),
          )
        }
      />
    );
  }
  return <input className="field min-w-0 flex-1 font-mono text-[13px]" aria-label={field} value={typeof value === "string" ? value : ""} onChange={(e) => onChange(e.target.value)} />;
}

// ---- Tabs ----

type Tab = "rules" | "nodes" | "groups" | "yaml";

function RulesTab({ draft, set, types, rules }: { draft: Override; set: (o: Override) => void; types: RuleTypes; rules: Rule[] }) {
  const { t } = useT();
  const r = draft.rules ?? {};
  const [adding, setAdding] = useState<"prepend" | "append">();
  const [check, setCheck] = useState<RuleCheck>({ line: "" });
  const put = (k: "prepend" | "append" | "delete", v: string[]) => set({ ...draft, rules: { ...r, [k]: v } });
  const own = rules.filter((x) => x.type !== "MATCH" && !x.error && x.source !== "device").map((x) => x.line);
  const lines = (k: "prepend" | "append" | "delete") => (
    <ul className="space-y-1">
      {(r[k] ?? []).map((line, i) => (
        <li key={`${i}${line}`} className="flex min-w-0 items-center gap-2 rounded-lg bg-fg/[0.03] px-2.5 py-1.5" data-rule={k}>
          <Mono className={`min-w-0 flex-1 ${k === "delete" ? "text-muted line-through decoration-muted/60" : ""}`}>{line}</Mono>
          <button type="button" className="btn-icon h-6 w-6 shrink-0" aria-label={t("ovr.removeLine", { line })} onClick={() => put(k, (r[k] ?? []).filter((_, j) => j !== i))}>
            <X size={12} />
          </button>
        </li>
      ))}
    </ul>
  );
  const form = (k: "prepend" | "append") =>
    adding === k && (
      <div className="rounded-lg border border-line p-3">
        <RuleForm types={types} adding onCheck={setCheck} onSubmit={() => check.ok && (put(k, [...(r[k] ?? []), check.line]), setAdding(undefined))} />
        <div className="mt-3 flex justify-end gap-2">
          <button type="button" className="btn-ghost" onClick={() => setAdding(undefined)}>
            {t("route.cancel")}
          </button>
          <button
            type="button"
            className="btn-primary"
            disabled={!check.ok}
            onClick={() => {
              put(k, [...(r[k] ?? []), check.line]);
              setAdding(undefined);
            }}
          >
            {t("rules.addBtn")}
          </button>
        </div>
      </div>
    );
  return (
    <div className="space-y-5">
      <Section title={t("ovr.rules.prepend")} hint={t("ovr.rules.prependHint")} action={!adding && addButton(t("rules.addBtn"), () => setAdding("prepend"))}>
        {lines("prepend")}
        {form("prepend")}
      </Section>
      <Section title={t("ovr.rules.append")} hint={t("ovr.rules.appendHint")} action={!adding && addButton(t("rules.addBtn"), () => setAdding("append"))}>
        {lines("append")}
        {form("append")}
      </Section>
      <Section title={t("ovr.rules.delete")} hint={t("ovr.rules.deleteHint")}>
        {lines("delete")}
        <select className="field w-full font-mono text-[13px]" value="" aria-label={t("ovr.rules.deletePick")} onChange={(e) => e.target.value && put("delete", [...(r.delete ?? []), e.target.value])}>
          <option value="">{t("ovr.rules.deletePick")}</option>
          {own
            .filter((l) => !(r.delete ?? []).includes(l))
            .map((l) => (
              <option key={l}>{l}</option>
            ))}
        </select>
      </Section>
    </div>
  );
}

function NodesTab({ draft, set, names, patchFields, policies }: { draft: Override; set: (o: Override) => void; names: string[]; patchFields: string[]; policies: string[] }) {
  const { t } = useT();
  const n = draft.nodes ?? {};
  const put = (x: Partial<NonNullable<Override["nodes"]>>) => set({ ...draft, nodes: { ...n, ...x } });
  const patches = n.patch ?? [];
  const setPatch = (i: number, p: NodePatch) => put({ patch: patches.map((x, j) => (j === i ? p : x)) });
  const [links, setLinks] = useState("");
  const add = n.add ?? [];
  const via = n.via ?? {};
  return (
    <div className="space-y-5">
      <datalist id="ovr-policies">
        {policies.map((p) => (
          <option key={p} value={p} />
        ))}
      </datalist>
      <Section title={t("ovr.nodes.remove")} hint={t("ovr.nodes.removeHint")} action={addButton(t("ovr.nodes.addPattern"), () => put({ remove: [...(n.remove ?? []), ""] }))}>
        <ul className="space-y-1.5">
          {(n.remove ?? []).map((p, i) => (
            <li key={i} className="flex min-w-0 items-center gap-2">
              <input
                className="field min-w-0 flex-1 font-mono text-[13px]"
                aria-label={t("ovr.nodes.pattern")}
                placeholder="^Expire|Traffic"
                value={p}
                onChange={(e) => put({ remove: (n.remove ?? []).map((x, j) => (j === i ? e.target.value : x)) })}
              />
              <MatchCount pattern={p} names={names} />
              <button type="button" className="btn-icon shrink-0" aria-label={t("ovr.remove")} onClick={() => put({ remove: (n.remove ?? []).filter((_, j) => j !== i) })}>
                <X size={13} />
              </button>
            </li>
          ))}
        </ul>
      </Section>
      <Section title={t("ovr.nodes.patch")} hint={t("ovr.nodes.patchHint")} action={addButton(t("ovr.nodes.addPatch"), () => put({ patch: [...patches, { match: "", set: {} }] }))}>
        {patches.map((p, i) => {
          const set_ = p.set ?? {};
          const unused = patchFields.filter((f) => !(f in set_));
          return (
            <div key={i} className="space-y-2 rounded-lg border border-line p-3" data-patch>
              <div className="flex min-w-0 items-center gap-2">
                <span className="w-28 shrink-0 text-[13px] text-muted">{t("ovr.nodes.match")}</span>
                <input className="field min-w-0 flex-1 font-mono text-[13px]" aria-label={t("ovr.nodes.match")} placeholder="HK|JP" value={p.match} onChange={(e) => setPatch(i, { ...p, match: e.target.value })} />
                <MatchCount pattern={p.match} names={names} />
                <button type="button" className="btn-icon shrink-0" aria-label={t("ovr.remove")} onClick={() => put({ patch: patches.filter((_, j) => j !== i) })}>
                  <Trash2 size={13} />
                </button>
              </div>
              {Object.entries(set_).map(([f, v]) => (
                <div key={f} className="flex min-w-0 items-center gap-2">
                  <span className={`w-28 shrink-0 truncate font-mono text-[12.5px] ${f === "tls.insecure" && v === true ? "text-bad" : "text-muted"}`} title={f}>
                    {f}
                  </span>
                  <FieldInput field={f} value={v} onChange={(x) => setPatch(i, { ...p, set: { ...set_, [f]: x } })} />
                  {f === "tls.insecure" && v === true && <span className="text-[13px] text-bad">{t("ovr.insecureField")}</span>}
                  <span className="flex-1" />
                  <button
                    type="button"
                    className="btn-icon shrink-0"
                    aria-label={t("ovr.remove")}
                    onClick={() => setPatch(i, { ...p, set: Object.fromEntries(Object.entries(set_).filter(([k]) => k !== f)) })}
                  >
                    <X size={13} />
                  </button>
                </div>
              ))}
              <div className="flex min-w-0 flex-wrap items-center gap-2">
                <span className="w-28 shrink-0 text-[13px] text-muted">{t("ovr.nodes.via")}</span>
                <input className="field min-w-0 flex-1" list="ovr-policies" aria-label={t("ovr.nodes.via")} placeholder={t("ovr.none")} value={p.via ?? ""} onChange={(e) => setPatch(i, { ...p, via: e.target.value || undefined })} />
                {unused.length > 0 && (
                  <select
                    className="field h-8 w-40 text-[13px]"
                    value=""
                    aria-label={t("ovr.nodes.addField")}
                    onChange={(e) => e.target.value && setPatch(i, { ...p, set: { ...set_, [e.target.value]: boolFields.includes(e.target.value) ? true : intFields.includes(e.target.value) ? 0 : listFields.includes(e.target.value) ? [] : e.target.value === "transport.headers" ? {} : "" } })}
                  >
                    <option value="">{t("ovr.nodes.addField")}</option>
                    {unused.map((f) => (
                      <option key={f}>{f}</option>
                    ))}
                  </select>
                )}
              </div>
            </div>
          );
        })}
      </Section>
      <Section title={t("ovr.nodes.add")} hint={t("ovr.nodes.addHint")}>
        <ul className="space-y-1.5">
          {add.map((e, i) => {
            const name = entryName(e);
            return (
              <li key={i} className="flex min-w-0 flex-wrap items-center gap-2 rounded-lg bg-fg/[0.03] px-2.5 py-1.5" data-added={name}>
                <span className="min-w-0 flex-1 truncate font-medium">{name || "—"}</span>
                <span className="shrink-0 font-mono text-[12px] text-muted">{e.uri ? e.uri.split("://")[0] : e.type}</span>
                <input
                  className="field h-7 w-40 text-[13px]"
                  list="ovr-policies"
                  aria-label={t("ovr.nodes.viaFor", { name })}
                  placeholder={t("ovr.nodes.via")}
                  value={via[name] ?? ""}
                  onChange={(ev) => put({ via: { ...via, [name]: ev.target.value } })}
                />
                <button
                  type="button"
                  className="btn-icon h-6 w-6 shrink-0"
                  aria-label={t("ovr.remove")}
                  onClick={() => put({ add: add.filter((_, j) => j !== i), via: Object.fromEntries(Object.entries(via).filter(([k]) => k !== name)) })}
                >
                  <X size={12} />
                </button>
              </li>
            );
          })}
        </ul>
        <textarea className="field h-20 w-full resize-none py-2 font-mono text-[13px]" placeholder={"vless://…#US\ntrojan://…#HK"} aria-label={t("ovr.nodes.links")} value={links} onChange={(e) => setLinks(e.target.value)} />
        <div className="flex justify-end">
          {addButton(
            t("ovr.nodes.addLinks"),
            () => {
              const uris = links
                .split(/\s+/)
                .map((s) => s.trim())
                .filter((s) => /^[a-z][a-z0-9+.-]*:\/\//i.test(s));
              put({ add: [...add, ...uris.map((uri) => ({ uri }))] });
              setLinks("");
            },
            !links.trim(),
          )}
        </div>
      </Section>
    </div>
  );
}

const groupTypes = ["select", "url-test", "fallback", "load-balance"];

function GroupsTab({ draft, set, types, subs }: { draft: Override; set: (o: Override) => void; types: RuleTypes; subs: string[] }) {
  const { t } = useT();
  const g = draft.groups ?? {};
  const put = (x: Partial<NonNullable<Override["groups"]>>) => set({ ...draft, groups: { ...g, ...x } });
  const members = g.members ?? {};
  const added: { at: "prepend" | "append"; i: number; g: GroupDef }[] = [
    ...(g.prepend ?? []).map((x, i) => ({ at: "prepend" as const, i, g: x })),
    ...(g.append ?? []).map((x, i) => ({ at: "append" as const, i, g: x })),
  ];
  const memberChoices = ["DIRECT", "REJECT", ...types.policies.filter((p) => p !== "DIRECT" && p !== "REJECT"), ...added.map((a) => a.g.name).filter(Boolean)];
  const setAdded = (at: "prepend" | "append", i: number, x: GroupDef | undefined, moveTo?: "prepend" | "append") => {
    const from = [...(g[at] ?? [])];
    if (x && (!moveTo || moveTo === at)) {
      from[i] = x;
      put({ [at]: from });
      return;
    }
    from.splice(i, 1);
    if (x && moveTo) put({ [at]: from, [moveTo]: [...(g[moveTo] ?? []), x] });
    else put({ [at]: from });
  };
  return (
    <div className="space-y-5">
      <Section title={t("ovr.groups.members")} hint={t("ovr.groups.membersHint")}>
        {Object.entries(members).map(([name, m]) => (
          <div key={name} className="space-y-1.5 rounded-lg border border-line p-3" data-members={name}>
            <div className="flex items-center justify-between gap-2">
              <span className="truncate font-medium">{name}</span>
              <button type="button" className="btn-icon shrink-0" aria-label={t("ovr.remove")} onClick={() => put({ members: Object.fromEntries(Object.entries(members).filter(([k]) => k !== name)) })}>
                <Trash2 size={13} />
              </button>
            </div>
            {(["prepend", "append", "delete"] as const).map((k) => (
              <NameList
                key={k}
                label={t(`ovr.groups.${k}` as Key)}
                values={m[k] ?? []}
                options={k === "delete" ? memberChoices : memberChoices.filter((x) => x !== name)}
                onChange={(v) => put({ members: { ...members, [name]: { ...m, [k]: v } } })}
              />
            ))}
          </div>
        ))}
        <select className="field w-full" value="" aria-label={t("ovr.groups.pickGroup")} onChange={(e) => e.target.value && put({ members: { ...members, [e.target.value]: {} } })}>
          <option value="">{t("ovr.groups.pickGroup")}</option>
          {types.groups
            .filter((x) => !(x in members))
            .map((x) => (
              <option key={x}>{x}</option>
            ))}
        </select>
      </Section>
      <Section title={t("ovr.groups.add")} hint={t("ovr.groups.addHint")} action={addButton(t("ovr.groups.addGroup"), () => put({ append: [...(g.append ?? []), { name: "", type: "select", proxies: [] }] }))}>
        {added.map(({ at, i, g: x }) => (
          <div key={`${at}${i}`} className="space-y-1.5 rounded-lg border border-line p-3" data-added-group>
            <div className="flex min-w-0 flex-wrap items-center gap-2">
              <input className="field min-w-0 flex-1" aria-label={t("ovr.groups.name")} placeholder={t("ovr.groups.name")} value={x.name} onChange={(e) => setAdded(at, i, { ...x, name: e.target.value })} />
              <select className="field w-32" aria-label={t("ovr.groups.type")} value={x.type} onChange={(e) => setAdded(at, i, { ...x, type: e.target.value })}>
                {(groupTypes.includes(x.type) ? groupTypes : [...groupTypes, x.type]).map((ty) => (
                  <option key={ty}>{ty}</option>
                ))}
              </select>
              <select className="field w-44" aria-label={t("ovr.groups.where")} value={at} onChange={(e) => setAdded(at, i, x, e.target.value as "prepend" | "append")}>
                <option value="prepend">{t("ovr.groups.wherePrepend")}</option>
                <option value="append">{t("ovr.groups.whereAppend")}</option>
              </select>
              <button type="button" className="btn-icon shrink-0" aria-label={t("ovr.remove")} onClick={() => setAdded(at, i, undefined)}>
                <Trash2 size={13} />
              </button>
            </div>
            <NameList label={t("ovr.groups.proxies")} values={x.proxies ?? []} options={memberChoices.filter((m) => m !== x.name)} onChange={(v) => setAdded(at, i, { ...x, proxies: v })} />
            {subs.length > 0 && <NameList label={t("ovr.groups.use")} values={x.use ?? []} options={subs} onChange={(v) => setAdded(at, i, { ...x, use: v })} />}
            {!!x.use?.length && (
              <div className="flex min-w-0 items-center gap-1.5">
                <span className="w-20 shrink-0 text-[13px] text-muted">{t("subEdit.filter")}</span>
                <input className="field min-w-0 flex-1 font-mono text-[13px]" aria-label={t("subEdit.filter")} value={x.filter ?? ""} onChange={(e) => setAdded(at, i, { ...x, filter: e.target.value || undefined })} />
              </div>
            )}
          </div>
        ))}
      </Section>
      <Section title={t("ovr.groups.deleteTitle")} hint={t("ovr.groups.deleteHint")}>
        <NameList label={t("ovr.groups.deleteLabel")} values={g.delete ?? []} options={types.groups} onChange={(v) => put({ delete: v })} />
      </Section>
    </div>
  );
}

// ---- Editor ----

// OverrideEditor edits one override: Rules, Nodes, Groups, or all of it as
// YAML (Advanced). Save comes after a preview of exactly what is saved.
export function OverrideEditor({
  initial,
  isNew,
  fixedScope,
  subs,
  patchFields,
  onClose,
  onSaved,
}: {
  initial: Override;
  isNew: boolean;
  fixedScope: boolean;
  subs: string[];
  patchFields: string[];
  onClose: () => void;
  onSaved: () => void;
}) {
  const { t } = useT();
  const toast = useToast();
  const { refresh } = useApp();
  const undo = useUndoToast(onSaved);
  const [draft, setDraft] = useState<Override>(initial);
  const [tab, setTab] = useState<Tab>("rules");
  const [yaml, setYaml] = useState("");
  const [yamlDirty, setYamlDirty] = useState(false);
  const [types, setTypes] = useState<RuleTypes>();
  const [rules, setRules] = useState<Rule[]>([]);
  // Node names by source ("profile", "subscription:<name>") as overrides
  // see them: a subscription's after its filter and renames, before any
  // override (so "matches N" counts nodes an override already removes).
  const [bySource, setBySource] = useState<Record<string, string[]>>({});
  const [preview, setPreview] = useState<{ key: string; res: OverrideChange }>();
  const [phase, setPhase] = useState<"edit" | "preview">("edit");
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    api.ruleTypes().then(setTypes, toast.fail);
    api.rules().then((r) => setRules(r.rules), () => {});
    api.nodes().then(
      (r) => setBySource((m) => ({ ...m, profile: r.nodes.filter((x: NodeInfo) => x.source === "profile").map((x) => x.name) })),
      () => {},
    );
    for (const s of subs)
      api.previewSubscription({ name: s }).then(
        (p) => setBySource((m) => ({ ...m, [subScope(s)]: p.nodes.filter((x) => x.kept).map((x) => x.name) })),
        () => {},
      );
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  const names = useMemo(() => (draft.scope === SCOPE_ALL ? Object.values(bySource).flat() : (bySource[draft.scope] ?? [])), [bySource, draft.scope]);
  const request = () => (tab === "yaml" && yamlDirty ? { yaml } : { override: clean(draft) });
  const key = JSON.stringify(request());
  const fresh = preview?.key === key ? preview.res : undefined;

  // Saving sends the revision the preview was of: if the profile changed
  // since, the daemon refuses and the person previews again.
  const send = (dry: boolean) => {
    const r = request();
    const expect = dry ? undefined : fresh?.revision;
    return r.yaml !== undefined ? api.setOverrideYAML(r.yaml, dry, expect) : api.setOverride(r.override!, dry, expect);
  };

  const switchTab = async (next: Tab) => {
    if (next === tab) return;
    if (tab === "yaml" && yamlDirty) {
      // YAML edits come back as fields only once the daemon has read them.
      setBusy(true);
      try {
        const res = await api.setOverrideYAML(yaml, true);
        if (res.override) setDraft(res.override);
        setYamlDirty(false);
      } catch (e) {
        toast.fail(e);
        return;
      } finally {
        setBusy(false);
      }
    }
    if (next === "yaml") {
      setYaml(toYAML(clean(draft)));
      setYamlDirty(false);
    }
    setTab(next);
  };

  const runPreview = async () => {
    setBusy(true);
    try {
      const res = await send(true);
      setPreview({ key, res });
      setPhase("preview");
    } catch (e) {
      toast.fail(e);
    } finally {
      setBusy(false);
    }
  };

  const save = async () => {
    if (!fresh) return;
    setBusy(true);
    try {
      const ch = await send(false);
      refresh();
      onSaved();
      await undo(ch);
    } catch (e) {
      toast.fail(e);
    } finally {
      setBusy(false);
    }
  };

  const scopeLabel = (s: string) => (s === SCOPE_ALL ? t("ovr.scopeAll") : s.replace(/^subscription:/, ""));
  const scopes = [SCOPE_ALL, ...subs.map(subScope)];
  if (!scopes.includes(draft.scope)) scopes.push(draft.scope);
  const policies = types ? types.policies : [];

  return (
    <Modal
      wide
      title={isNew ? t("ovr.newTitle") : t("ovr.editTitle", { name: initial.name })}
      onClose={onClose}
      footer={
        phase === "edit" ? (
          <>
            <span className="mr-auto self-center text-[13px] text-muted">{t("ovr.previewFirst")}</span>
            <button className="btn-ghost" onClick={onClose}>
              {t("route.cancel")}
            </button>
            <button className="btn-primary" disabled={busy || !draft.name.trim() && !(tab === "yaml" && yamlDirty)} onClick={runPreview}>
              {busy && <Loader2 size={13} className="animate-spin" />} {t("ovr.preview")}
            </button>
          </>
        ) : (
          <>
            <span className="mr-auto self-center text-[13px] text-muted">{t("ovr.savesPoint")}</span>
            <button className="btn-ghost" onClick={() => setPhase("edit")}>
              {t("ovr.back")}
            </button>
            <button className="btn-primary" disabled={busy || !fresh} onClick={save}>
              {busy && <Loader2 size={13} className="animate-spin" />} {t("ovr.save")}
            </button>
          </>
        )
      }
    >
      {phase === "preview" && fresh ? (
        <div className="space-y-3" data-preview>
          <div className="text-[14px] font-medium">{t("ovr.previewTitle", { name: (fresh.override ?? clean(draft)).name })}</div>
          <OverrideDiffView diff={fresh.diff} />
        </div>
      ) : (
        <div className="space-y-4 text-[14px]">
          <div className="flex flex-wrap items-center gap-x-4 gap-y-2">
            <label className="flex min-w-[14rem] flex-1 items-center gap-2">
              <span className="shrink-0 text-muted">{t("ovr.name")}</span>
              <input
                autoFocus={isNew}
                className="field min-w-0 flex-1"
                value={draft.name}
                disabled={!isNew || (tab === "yaml" && yamlDirty)}
                placeholder={t("ovr.namePlaceholder")}
                onChange={(e) => setDraft({ ...draft, name: e.target.value })}
              />
            </label>
            <label className="flex items-center gap-2">
              <span className="shrink-0 text-muted">{t("ovr.scope")}</span>
              {fixedScope ? (
                <span className="max-w-[12rem] truncate font-medium" data-scope={draft.scope}>
                  {scopeLabel(draft.scope)}
                </span>
              ) : (
                <select className="field w-48" value={draft.scope} onChange={(e) => setDraft({ ...draft, scope: e.target.value })} disabled={tab === "yaml" && yamlDirty}>
                  {scopes.map((s) => (
                    <option key={s} value={s}>
                      {scopeLabel(s)}
                    </option>
                  ))}
                </select>
              )}
            </label>
            <div className="flex items-center gap-2">
              <span className="text-muted">{on(draft) ? t("ovr.on") : t("ovr.off")}</span>
              <Switch label={t("ovr.switch", { name: draft.name })} on={on(draft)} disabled={tab === "yaml" && yamlDirty} onChange={(v) => setDraft({ ...draft, enabled: v ? undefined : false })} />
            </div>
          </div>
          <Segmented
            value={tab}
            onChange={switchTab}
            options={[
              { value: "rules", label: t("ovr.tab.rules") },
              { value: "nodes", label: t("ovr.tab.nodes") },
              { value: "groups", label: t("ovr.tab.groups") },
              { value: "yaml", label: t("ovr.tab.yaml") },
            ]}
          />
          {!types ? (
            <p className="text-muted" role="status">
              {t("page.loading")}
            </p>
          ) : tab === "rules" ? (
            <RulesTab draft={draft} set={setDraft} types={types} rules={rules} />
          ) : tab === "nodes" ? (
            <NodesTab draft={draft} set={setDraft} names={names} patchFields={patchFields} policies={policies} />
          ) : tab === "groups" ? (
            <GroupsTab draft={draft} set={setDraft} types={types} subs={subs} />
          ) : (
            <div className="space-y-2">
              <p className="text-[13px] text-muted">{t("ovr.yamlHint")}</p>
              <textarea
                className="field h-72 w-full resize-y py-2 font-mono text-[13px] leading-relaxed"
                aria-label={t("ovr.tab.yaml")}
                spellCheck={false}
                autoCapitalize="off"
                value={yaml}
                onChange={(e) => {
                  setYaml(e.target.value);
                  setYamlDirty(true);
                }}
              />
            </div>
          )}
        </div>
      )}
    </Modal>
  );
}
