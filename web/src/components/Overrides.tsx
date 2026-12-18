import { AlertTriangle, ArrowDown, ArrowUp, Layers, Loader2, Pencil, Plus, Trash2 } from "lucide-react";
import { useEffect, useRef, useState } from "react";
import {
  api,
  type Change,
  type CVRKind,
  type NodeInfo,
  type Override,
  type OverrideChange,
  type OverrideCVRResult,
  type OverrideInfo,
} from "../api";
import { useT, type Key, type T } from "../i18n";
import { useApp } from "../state";
import { Modal, Segmented, Switch, useToast } from "./ui";

import { OverrideDiffView, securityChange, WarningLine } from "./OverrideDiff";
import { OverrideEditor } from "./OverrideEditor";
import { on, SCOPE_ALL } from "./overrideScope";
import { useUndoToast } from "./useOverrideUndoToast";

export { SCOPE_ALL,subScope } from "./overrideScope";

// Overrides (docs/profile.md, "Overrides"): the person's own changes to a
// subscription's lines, or to every subscription's, kept apart so they
// survive updates and imports. The Subscriptions page lists them by scope;
// the editor changes one, always previewing the daemon's diff first.

// OverridesLink is what a scope shows on the Subscriptions page: a quiet
// "Overrides" link while it has none, else how many (and how many off),
// with a mark when one has warnings.
export function OverridesLink({ items, label, onOpen }: { items: OverrideInfo[]; label: string; onOpen: () => void }) {
  const { t } = useT();
  const off = items.filter((o) => !on(o)).length;
  const warned = items.some((o) => o.warnings?.length);
  if (!items.length)
    return (
      <button type="button" className="text-[13px] text-muted hover:text-fg hover:underline" onClick={onOpen} data-overrides-link>
        {label}
      </button>
    );
  return (
    <button type="button" className="inline-flex min-w-0 items-center gap-1.5 text-[13px] text-accent2 hover:underline" onClick={onOpen} data-overrides-link>
      <span className="truncate">{off ? t("ovr.countOff", { n: items.length, off }) : t("ovr.count", { n: items.length })}</span>
      {warned && <AlertTriangle size={12} className="shrink-0 text-warn" aria-label={t("ovr.hasWarnings")} />}
    </button>
  );
}

// ---- Clash Verge Rev import ----

const cvrKinds: CVRKind[] = ["", "rules", "proxies", "groups", "merge"];

export function CVRImport({ scope, onClose, onSaved }: { scope: string; onClose: () => void; onSaved: () => void }) {
  const { t } = useT();
  const toast = useToast();
  const { refresh } = useApp();
  const undo = useUndoToast(onSaved);
  const file = useRef<HTMLInputElement>(null);
  const [text, setText] = useState("");
  const [kind, setKind] = useState<CVRKind>("");
  const [name, setName] = useState("");
  const [fileName, setFileName] = useState("");
  const [preview, setPreview] = useState<{ key: string; res: OverrideCVRResult }>();
  const [busy, setBusy] = useState(false);
  const req = { yaml: text, kind, name: name.trim() || fileName || undefined, scope };
  const key = JSON.stringify(req);
  const fresh = preview?.key === key ? preview.res : undefined;
  const run = async (dry: boolean) => {
    setBusy(true);
    try {
      const res = await api.importCVR({ ...req, dry_run: dry, expect_revision: dry ? undefined : fresh?.revision });
      if (dry) setPreview({ key, res });
      else {
        refresh();
        onSaved();
        await undo(res);
      }
    } catch (e) {
      toast.fail(e);
    } finally {
      setBusy(false);
    }
  };
  return (
    <Modal
      wide
      title={t("ovr.cvr.title")}
      onClose={onClose}
      footer={
        <>
          <button className="btn-ghost" disabled={!text.trim() || busy} onClick={() => run(true)}>
            {t("imp.preview")}
          </button>
          <button className="btn-primary" disabled={!fresh || busy} onClick={() => run(false)}>
            {busy && <Loader2 size={13} className="animate-spin" />} {t("ovr.save")}
          </button>
        </>
      }
    >
      <div className="space-y-3 text-[14px]">
        <p className="text-[13px] text-muted">{t("ovr.cvr.body")}</p>
        <div className="flex flex-wrap items-center gap-2">
          <button className="btn-ghost" disabled={busy} onClick={() => file.current?.click()}>
            {t("ovr.cvr.file")}
          </button>
          {fileName && <span className="truncate text-[13px] text-muted">{fileName}</span>}
        </div>
        <input
          ref={file}
          type="file"
          accept=".yaml,.yml,.txt"
          className="hidden"
          aria-label={t("ovr.cvr.file")}
          onChange={async (e) => {
            const f = e.target.files?.[0];
            if (f) {
              if (f.size > 1024 * 1024) toast.fail(t("ovr.cvr.tooLarge"));
              else {
                try {
                  setText(await f.text());
                  setFileName(f.name.replace(/\.(ya?ml|txt)$/i, "").slice(0, 64));
                } catch {
                  toast.fail(t("backup.readFailed"));
                }
              }
            }
            e.target.value = "";
          }}
        />
        <textarea
          className="field h-36 w-full resize-none py-2 font-mono text-[13px]"
          aria-label={t("ovr.cvr.text")}
          placeholder={"prepend:\n  - DOMAIN-SUFFIX,example.com,DIRECT"}
          spellCheck={false}
          value={text}
          onChange={(e) => setText(e.target.value)}
        />
        <div className="flex flex-wrap items-center gap-x-4 gap-y-2">
          <div className="flex items-center gap-2">
            <span className="text-muted">{t("ovr.cvr.kind")}</span>
            <Segmented compact value={kind} onChange={setKind} options={cvrKinds.map((k) => ({ value: k, label: t(`ovr.cvr.kind.${k || "auto"}` as Key) }))} />
          </div>
          <label className="flex min-w-[12rem] flex-1 items-center gap-2">
            <span className="shrink-0 text-muted">{t("ovr.name")}</span>
            <input className="field min-w-0 flex-1" placeholder={fileName || "cvr"} value={name} onChange={(e) => setName(e.target.value)} />
          </label>
        </div>
        {fresh && (
          <div className="rounded-lg bg-fg/[0.03] p-3" role="status" data-cvr-preview>
            <div className="mb-2 font-medium">{t("ovr.previewTitle", { name: fresh.override.name })}</div>
            <OverrideDiffView diff={fresh.diff} skipped={fresh.skipped} />
            {!!fresh.rule_sets?.length && <div className="mt-2 text-[13px] text-muted">{t("ovr.cvr.ruleSets", { names: fresh.rule_sets.map((r) => r.name).join(", ") })}</div>}
          </div>
        )}
      </div>
    </Modal>
  );
}

// ---- One scope's overrides ----

function opsSummary(o: Override, t: T): string {
  const rules = (o.rules?.prepend?.length ?? 0) + (o.rules?.append?.length ?? 0) + (o.rules?.delete?.length ?? 0);
  const nodes = (o.nodes?.remove?.length ?? 0) + (o.nodes?.patch?.length ?? 0) + (o.nodes?.add?.length ?? 0);
  const groups = (o.groups?.prepend?.length ?? 0) + (o.groups?.append?.length ?? 0) + (o.groups?.delete?.length ?? 0) + Object.keys(o.groups?.members ?? {}).length;
  const parts = [rules && t("ovr.ops.rules", { n: rules }), nodes && t("ovr.ops.nodes", { n: nodes }), groups && t("ovr.ops.groups", { n: groups })].filter(Boolean);
  return parts.length ? parts.join(" · ") : t("ovr.ops.none");
}

type View = { kind: "list" } | { kind: "edit"; o: Override; isNew: boolean } | { kind: "cvr" };

// OverridesDialog lists one scope's overrides (switch, order, edit,
// remove) and opens the editor and the Clash Verge Rev import. all is
// every override, in order: moving uses positions in it.
export function OverridesDialog({
  scope,
  title,
  all,
  patchFields,
  subs,
  onClose,
  onChanged,
}: {
  scope: string;
  title: string;
  all: OverrideInfo[];
  patchFields: string[];
  subs: string[];
  onClose: () => void;
  onChanged: () => void;
}) {
  const { t } = useT();
  const toast = useToast();
  const { refresh } = useApp();
  const undo = useUndoToast(onChanged);
  const [view, setView] = useState<View>({ kind: "list" });
  const [busy, setBusy] = useState<string>();
  const [removing, setRemoving] = useState<{ name: string; res: OverrideChange }>();
  const [enabling, setEnabling] = useState<{ name: string; res: OverrideChange }>();
  const items = all.filter((o) => o.scope === scope);
  const fixed = scope !== SCOPE_ALL;

  const act = async (name: string, f: () => Promise<Change | undefined>) => {
    setBusy(name);
    try {
      const ch = await f();
      if (ch) {
        refresh();
        onChanged();
        await undo(ch);
      }
    } catch (e) {
      toast.fail(e);
    } finally {
      setBusy(undefined);
    }
  };
  const move = (o: OverrideInfo, dir: -1 | 1) => {
    const i = items.indexOf(o);
    const other = items[i + dir];
    if (!other) return;
    act(o.name, () => api.moveOverride(o.name, all.indexOf(other)));
  };
  // Switching on previews first: an override that turns certificate
  // checks off or sends credentials in the clear is confirmed with its
  // security change shown, as saving it is. Switching off is one click.
  const toggle = async (o: OverrideInfo, v: boolean) => {
    if (!v) return act(o.name, () => api.enableOverride(o.name, false));
    setBusy(o.name);
    let res: OverrideChange;
    try {
      res = await api.enableOverride(o.name, true, true);
    } catch (e) {
      toast.fail(e);
      setBusy(undefined);
      return;
    }
    setBusy(undefined);
    if (securityChange(res.diff)) setEnabling({ name: o.name, res });
    else act(o.name, () => api.enableOverride(o.name, true, false, res.revision));
  };
  const askRemove = async (o: OverrideInfo) => {
    setBusy(o.name);
    try {
      setRemoving({ name: o.name, res: await api.removeOverride(o.name, true) });
    } catch (e) {
      toast.fail(e);
    } finally {
      setBusy(undefined);
    }
  };

  if (view.kind === "edit")
    return (
      <OverrideEditor
        initial={view.o}
        isNew={view.isNew}
        fixedScope={fixed}
        subs={subs}
        patchFields={patchFields}
        onClose={() => setView({ kind: "list" })}
        onSaved={() => {
          setView({ kind: "list" });
          onChanged();
        }}
      />
    );
  if (view.kind === "cvr")
    return (
      <CVRImport
        scope={scope}
        onClose={() => setView({ kind: "list" })}
        onSaved={() => {
          setView({ kind: "list" });
          onChanged();
        }}
      />
    );
  return (
    <Modal
      wide
      title={title}
      onClose={onClose}
      footer={
        <>
          <button className="btn-ghost mr-auto" onClick={() => setView({ kind: "cvr" })}>
            {t("ovr.cvr.open")}
          </button>
          <button className="btn-primary" onClick={() => setView({ kind: "edit", o: { name: "", scope }, isNew: true })}>
            <Plus size={14} /> {t("ovr.new")}
          </button>
        </>
      }
    >
      <p className="mb-3 text-[13px] text-muted">{scope === SCOPE_ALL ? t("ovr.bodyAll") : t("ovr.bodySub")}</p>
      {!items.length && <p className="rounded-lg bg-fg/[0.03] p-3 text-[14px] text-muted">{t("ovr.empty")}</p>}
      <ul className="space-y-2">
        {items.map((o, i) => (
          <li key={o.name} className="rounded-lg border border-line px-3 py-2.5" data-override={o.name}>
            <div className="flex min-w-0 items-center gap-3">
              <Switch label={t("ovr.switch", { name: o.name })} on={on(o)} disabled={!!busy} onChange={(v) => toggle(o, v)} />
              <div className="min-w-0 flex-1">
                <div className="truncate font-medium">{o.name}</div>
                <div className="truncate text-[13px] text-muted">
                  {on(o) ? (o.active ? opsSummary(o, t) : t("ovr.inactive")) : t("ovr.offHint")}
                </div>
              </div>
              {busy === o.name && <Loader2 size={13} className="shrink-0 animate-spin text-muted" />}
              <button className="btn-icon shrink-0 disabled:opacity-40" aria-label={t("ovr.moveUp", { name: o.name })} title={t("ovr.moveUp", { name: o.name })} disabled={!!busy || i === 0} onClick={() => move(o, -1)}>
                <ArrowUp size={14} />
              </button>
              <button className="btn-icon shrink-0 disabled:opacity-40" aria-label={t("ovr.moveDown", { name: o.name })} title={t("ovr.moveDown", { name: o.name })} disabled={!!busy || i === items.length - 1} onClick={() => move(o, 1)}>
                <ArrowDown size={14} />
              </button>
              <button className="btn-icon shrink-0" aria-label={t("ovr.edit", { name: o.name })} title={t("ovr.edit", { name: o.name })} onClick={() => setView({ kind: "edit", o: overrideOf(o), isNew: false })}>
                <Pencil size={14} />
              </button>
              <button className="btn-icon shrink-0 disabled:opacity-40" aria-label={t("ovr.delete", { name: o.name })} title={t("ovr.delete", { name: o.name })} disabled={!!busy} onClick={() => askRemove(o)}>
                <Trash2 size={14} />
              </button>
            </div>
            {!!o.warnings?.length && (
              <ul className="mt-1.5 space-y-0.5 text-[13px]">
                {o.warnings.map((w, j) => (
                  <WarningLine key={j} w={w} />
                ))}
              </ul>
            )}
            {enabling?.name === o.name && (
              <div className="mt-2 rounded-lg bg-fg/[0.03] p-3" role="status" data-enable-preview>
                <div className="mb-2 text-[14px] font-medium">{t("ovr.enableAsk", { name: o.name })}</div>
                <OverrideDiffView diff={enabling.res.diff} />
                <div className="mt-3 flex justify-end gap-2">
                  <button className="btn-ghost" onClick={() => setEnabling(undefined)}>
                    {t("route.cancel")}
                  </button>
                  <button
                    className="btn-primary"
                    disabled={!!busy}
                    onClick={() => {
                      setEnabling(undefined);
                      act(o.name, () => api.enableOverride(o.name, true, false, enabling.res.revision));
                    }}
                  >
                    {t("ovr.enableConfirm")}
                  </button>
                </div>
              </div>
            )}
            {removing?.name === o.name && (
              <div className="mt-2 rounded-lg bg-fg/[0.03] p-3" role="status" data-remove-preview>
                <div className="mb-2 text-[14px] font-medium">{t("ovr.deleteAsk", { name: o.name })}</div>
                <OverrideDiffView diff={removing.res.diff} />
                <div className="mt-3 flex justify-end gap-2">
                  <button className="btn-ghost" onClick={() => setRemoving(undefined)}>
                    {t("route.cancel")}
                  </button>
                  <button
                    className="btn-primary"
                    disabled={!!busy}
                    onClick={() => {
                      setRemoving(undefined);
                      act(o.name, () => api.removeOverride(o.name, false, removing.res.revision));
                    }}
                  >
                    {t("ovr.deleteConfirm")}
                  </button>
                </div>
              </div>
            )}
          </li>
        ))}
      </ul>
    </Modal>
  );
}

// overrideOf is the override as written, without how it applies.
function overrideOf(o: OverrideInfo): Override {
  const { active: _a, warnings: _w, ...rest } = o;
  void _a;
  void _w;
  return rest;
}

// ---- Elsewhere: marks on other pages ----

// OverrideMark is the quiet tag the Lines, Policy groups and Rules pages
// put on what an override added, changed or removed (styled like their
// source tags). With onOpen it is a button that opens the override.
// markShape is that quiet tag's look without its border colour, shared with
// the Lines page's service tags (Unlock.tsx), which need a border that
// stays visible on the current line's tint in dark mode.
export const markShape = "inline-flex items-center gap-1 rounded border px-1 py-px text-[11px] font-medium leading-none text-muted";
const markClass = `${markShape} border-line`;

export function OverrideMark({ text, title, onOpen, tone = "" }: { text: string; title?: string; onOpen?: () => void; tone?: string }) {
  const cls = `${markClass} min-w-[3.5rem] max-w-[20rem] shrink-[4] ${tone}`;
  const body = (
    <>
      <Layers size={9} className="shrink-0" aria-hidden />
      <span className="truncate">{text}</span>
    </>
  );
  if (!onOpen)
    return (
      <span className={cls} title={title ?? text} data-override-mark>
        {body}
      </span>
    );
  return (
    <button
      type="button"
      className={`${cls} hover:border-fg/25 hover:text-fg`}
      title={title ?? text}
      data-override-mark
      onClick={(e) => {
        e.stopPropagation();
        onOpen();
      }}
      onKeyDown={(e) => e.stopPropagation()}
    >
      {body}
    </button>
  );
}

// nodeMarks are the tags of a node an override added or changed: the
// title lists the fields each override changed (names, never values).
export function nodeMarks(n: NodeInfo | undefined, t: T): { name: string; text: string; title: string }[] {
  if (!n) return [];
  const out: { name: string; text: string; title: string }[] = [];
  if (n.added_by) out.push({ name: n.added_by, text: t("ovr.mark.added", { name: n.added_by }), title: t("ovr.mark.open", { name: n.added_by }) });
  const changed = n.changed_by ?? [];
  if (changed.length)
    out.push({
      name: changed[0].override,
      text: t("ovr.mark.changed", { names: changed.map((c) => c.override).join(", ") }),
      title: changed.map((c) => t("ovr.mark.changedFields", { name: c.override, fields: c.fields.join(", ") })).join("\n"),
    });
  return out;
}

// EditOverride opens override name's editor from another page: it loads
// what the editor needs (the override, its fields, the subscriptions).
export function EditOverride({ name, onClose, onSaved }: { name: string; onClose: () => void; onSaved?: () => void }) {
  const { t } = useT();
  const toast = useToast();
  const [ctx, setCtx] = useState<{ o: OverrideInfo; patchFields: string[]; subs: string[] }>();
  useEffect(() => {
    let live = true;
    Promise.all([api.overrides(), api.subscriptions()]).then(
      ([list, subs]) => {
        if (!live) return;
        const o = list.overrides.find((x) => x.name === name);
        if (!o) {
          toast.fail(new Error(t("ovr.mark.notFound", { name })));
          onClose();
          return;
        }
        setCtx({ o, patchFields: list.patch_fields, subs: subs.map((s) => s.name) });
      },
      (e) => {
        if (!live) return;
        toast.fail(e);
        onClose();
      },
    );
    return () => {
      live = false;
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [name]);
  if (!ctx) return null;
  return (
    <OverrideEditor
      initial={overrideOf(ctx.o)}
      isNew={false}
      fixedScope={ctx.o.scope !== SCOPE_ALL}
      subs={ctx.subs}
      patchFields={ctx.patchFields}
      onClose={onClose}
      onSaved={() => {
        onClose();
        onSaved?.();
      }}
    />
  );
}
