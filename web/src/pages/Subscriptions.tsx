import { changeText, reasonText } from "../errors";
import { useRef, useState, type KeyboardEvent, type MouseEvent } from "react";
import { Check, FileText, FileUp, Layers, Loader2, Plus, RefreshCw, Rss, SlidersHorizontal, Trash2 } from "lucide-react";
import { OverridesDialog, OverridesLink, SCOPE_ALL, subScope } from "../components/Overrides";
import { api, type Subscription } from "../api";
import { useApp } from "../state";
import { Empty, PageHeader, PageLoad, usePoll, useToast } from "../components/ui";
import { AddSubscriptionDialog } from "../components/dialogs";
import { PlanBar } from "../components/SubPlan";
import { SubscriptionEditor } from "../components/SubscriptionEditor";
import { useT, type T } from "../i18n";
import { usePrivacy } from "../privacy";

function ago(t: T, iso?: string) {
  if (!iso) return t("sub.never");
  const s = (Date.now() - new Date(iso).getTime()) / 1000;
  if (s < 60) return t("sub.justNow");
  if (s < 3600) return t("sub.min", { n: Math.floor(s / 60) });
  if (s < 86400) return t("sub.hour", { n: Math.floor(s / 3600) });
  return t("sub.day", { n: Math.floor(s / 86400) });
}

function maskURL(u: string) {
  try {
    const x = new URL(u);
    return `${x.protocol}//${x.host}/…`;
  } catch {
    return "…";
  }
}

export default function Subscriptions() {
  const { refresh } = useApp();
  const pv = usePrivacy();
  const toast = useToast();
  const { t } = useT();
  const { data, error, reload } = usePoll(api.subscriptions, 10000);
  const [adding, setAdding] = useState(false);
  const [updating, setUpdating] = useState<string>();
  const [switching, setSwitching] = useState<string>();
  const [replacing, setReplacing] = useState<string>();
  const [editing, setEditing] = useState<Subscription>();
  const replaceInput = useRef<HTMLInputElement>(null);
  const replaceTarget = useRef<string>();
  const ovr = usePoll(api.overrides, 10000);
  const [scope, setScope] = useState<string>();
  const overrides = ovr.data?.overrides ?? [];
  const inScope = (s: string) => overrides.filter((o) => o.scope === s);
  // Overrides whose subscription is gone wait for it; list them so they can be removed.
  const orphans = [...new Set(overrides.map((o) => o.scope))].filter((s) => s !== SCOPE_ALL && !data?.some((x) => subScope(x.name) === s));
  const scopeTitle = (s: string) => (s === SCOPE_ALL ? t("ovr.allTitle") : t("ovr.subTitle", { name: pv.name(s.replace(/^subscription:/, "")) }));

  const update = async (name?: string) => {
    setUpdating(name ?? "*");
    try {
      const res = await api.updateSubscriptions(name ? [name] : undefined);
      for (const r of res) r.error ? toast.fail(`${pv.name(r.name)}: ${pv.text(reasonText(r.error_code, r.error_args, r.error, t)?.text ?? r.error)}`) : toast.ok(t("sub.nodesResult", { name: pv.name(r.name), n: r.nodes }));
    } catch (e) {
      toast.fail(e);
    } finally {
      setUpdating(undefined);
      reload();
      refresh();
    }
  };

  // Clicking a card makes it the subscription in use. No optimistic move:
  // the teal state only follows the daemon, so a failed switch (the
  // daemon rolls back) leaves the original card selected.
  const select = async (s: Subscription) => {
    if (s.active || switching) return;
    setSwitching(s.name);
    try {
      const ch = await api.setActiveSubscription(s.name);
      toast.ok(pv.text(changeText(ch, t), [s.name]) || t("sub.switched", { name: pv.name(s.name) }));
    } catch (e) {
      toast.fail(e);
    } finally {
      setSwitching(undefined);
      reload();
      refresh();
    }
  };

  const replaceFile = async (file: File) => {
    const name = replaceTarget.current;
    if (!name) return;
    if (!/\.ya?ml$/i.test(file.name)) {
      toast.fail(t("sub.fileTypeError"));
      return;
    }
    if (file.size > 8 * 1024 * 1024) {
      toast.fail(t("sub.fileTooLarge"));
      return;
    }
    setReplacing(name);
    try {
      const content = await file.text();
      const ch = await api.replaceSubscriptionFile({ name, file_name: file.name, content });
      toast.ok(pv.text(changeText(ch, t), [name]) || t("sub.replaced", { name: pv.name(name) }));
    } catch (e) {
      toast.fail(e);
    } finally {
      setReplacing(undefined);
      reload();
      refresh();
    }
  };

  // Card actions never select the card.
  const stop = (e: MouseEvent) => e.stopPropagation();

  return (
    <>
      <PageHeader title={t("sub.title")} subtitle={t("sub.subtitle")}>
        {data && data.length > 0 && (
          <button className="btn-ghost" onClick={() => update()} disabled={!!updating}>
            <RefreshCw size={13} className={updating === "*" ? "animate-spin" : ""} /> {t("sub.updateAll")}
          </button>
        )}
        <button className="btn-primary" onClick={() => setAdding(true)}>
          <Plus size={14} /> {t("sub.add")}
        </button>
      </PageHeader>
      <div className="flex-1 space-y-3 overflow-y-auto px-10 pb-10">
        {!data && <PageLoad error={error} onRetry={reload} />}
        {data?.length === 0 && (
          <Empty icon={<Rss size={28} />} title={t("sub.empty")}>
            {t("sub.emptyBody")}
          </Empty>
        )}
        {data && ovr.data && (data.length > 0 || overrides.length > 0) &&
          (inScope(SCOPE_ALL).length ? (
            <div className="card flex items-center gap-4 p-4" data-overrides-scope={SCOPE_ALL}>
              <div className="flex h-10 w-10 shrink-0 items-center justify-center rounded-lg bg-fg/[0.05] text-muted">
                <Layers size={18} />
              </div>
              <div className="min-w-0 flex-1">
                <div className="font-medium">{t("ovr.allTitle")}</div>
                <OverridesLink items={inScope(SCOPE_ALL)} label={t("ovr.link")} onOpen={() => setScope(SCOPE_ALL)} />
              </div>
            </div>
          ) : (
            <div className="px-1" data-overrides-scope={SCOPE_ALL}>
              <OverridesLink items={[]} label={t("ovr.allTitle")} onOpen={() => setScope(SCOPE_ALL)} />
            </div>
          ))}
        {orphans.map((s) => (
          <div key={s} className="card flex items-center gap-4 p-4" data-overrides-scope={s}>
            <div className="flex h-10 w-10 shrink-0 items-center justify-center rounded-lg bg-fg/[0.05] text-muted">
              <Layers size={18} />
            </div>
            <div className="min-w-0 flex-1">
              <div className="truncate font-medium">{scopeTitle(s)}</div>
              <div className="text-[13px] text-warn">{t("ovr.orphan")}</div>
              <OverridesLink items={inScope(s)} label={t("ovr.link")} onOpen={() => setScope(s)} />
            </div>
          </div>
        ))}
        {data?.map((s) => {
          const active = !!s.active;
          const isFile = s.kind === "file";
          const busySwitch = switching === s.name;
          return (
            <div
              key={s.name}
              role="button"
              tabIndex={0}
              aria-pressed={active}
              aria-busy={busySwitch || undefined}
              aria-label={active ? `${pv.name(s.name)} · ${t("sub.inUse")}` : t("sub.use", { name: pv.name(s.name) })}
              data-subscription={s.name}
              data-active={active || undefined}
              onClick={() => select(s)}
              onKeyDown={(e: KeyboardEvent<HTMLDivElement>) => {
                // Only the card itself: Enter/Space on an inner button is that button's.
                if (e.target !== e.currentTarget) return;
                if (e.key === "Enter" || e.key === " ") {
                  e.preventDefault();
                  select(s);
                }
              }}
              className={`card relative flex items-center gap-4 p-4 transition-colors ${
                switching ? "cursor-wait" : "cursor-pointer"
              } ${
                active
                  ? // 1px border + 1.5px inset ring = the mockup's 2.5px teal
                    // edge, with no size change against an unselected card.
                    "border-[rgb(var(--sub-active))] bg-[rgb(var(--sub-active-bg))] shadow-[inset_0_0_0_1.5px_rgb(var(--sub-active)),0_10px_28px_rgb(var(--sub-active)/0.16)]"
                  : "hover:border-fg/20"
              }`}
            >
              {active && <span aria-hidden className="absolute bottom-4 left-0 top-4 w-1.5 rounded-r-full bg-[rgb(var(--sub-active))]" />}
              <div
                className={`flex h-10 w-10 shrink-0 items-center justify-center rounded-lg ${
                  active ? "bg-[rgb(var(--sub-active))] text-[rgb(var(--sub-active-on))]" : "bg-accent/10 text-accent-ink"
                }`}
              >
                {isFile ? <FileText size={18} /> : <Rss size={18} />}
              </div>
              <div className="min-w-0 flex-1">
                <div className="flex h-6 items-center gap-2">
                  <span className={`truncate ${active ? "font-bold text-fg" : "font-medium"}`}>{pv.name(s.name)}</span>
                  {active && (
                    <span className="shrink-0 rounded-full bg-[rgb(var(--sub-active))] px-2 py-0.5 text-[11px] font-semibold leading-4 text-[rgb(var(--sub-active-on))]">
                      {t("sub.inUse")}
                    </span>
                  )}
                </div>
                <div className="truncate text-[13px] text-muted">
                  {isFile ? (
                    <>
                      {t("sub.fileLine", { file: pv.name(s.file_name || s.name), nodes: s.nodes })}
                      {s.filter || s.exclude || s.rename?.length || s.flag ? ` · ${t("sub.customized")}` : ""}
                    </>
                  ) : (
                    <>
                      {pv.url(maskURL(s.url))} · {t("sub.line", { nodes: s.nodes, ago: ago(t, s.updated_at) })}
                      {" · "}
                      {s.interval ? t("sub.every", { interval: s.interval.replace(/0m0s$/, "").replace(/0s$/, "") }) : t("subEdit.manual")}
                      {s.filter || s.exclude || s.rename?.length || s.flag ? ` · ${t("sub.customized")}` : ""}
                    </>
                  )}
                </div>
                {ovr.data && (
                  <span onClick={stop}>
                    <OverridesLink items={inScope(subScope(s.name))} label={t("ovr.link")} onOpen={() => setScope(subScope(s.name))} />
                  </span>
                )}
                {s.usage && (s.usage.total > 0 || s.usage.expire) && <PlanBar usage={s.usage} selected={active} />}
                {s.last_error && (
                  <div className="mt-1 text-[13px] text-bad">
                    <div className="truncate">{t("sub.failing", { n: s.failures ?? 1, error: pv.text(reasonText(s.last_error_code, s.last_error_args, s.last_error, t)?.text ?? s.last_error) })}</div>
                    <div className="truncate text-muted">{s.updated_at ? t("sub.usingCache", { n: s.nodes, ago: ago(t, s.updated_at) }) : t("sub.neverOk")}</div>
                  </div>
                )}
              </div>
              {/* The check's slot is always reserved, so switching cards
                  does not shift the action buttons. */}
              <span aria-hidden className="flex h-8 w-8 shrink-0 items-center justify-center">
                {busySwitch ? (
                  <Loader2 size={18} className="animate-spin text-[rgb(var(--sub-active-text))]" />
                ) : active ? (
                  <span className="flex h-8 w-8 items-center justify-center rounded-full bg-[rgb(var(--sub-active))] text-[rgb(var(--sub-active-on))]">
                    <Check size={16} strokeWidth={3} />
                  </span>
                ) : null}
              </span>
              {isFile ? (
                <button
                  className="btn-icon"
                  aria-label={t("sub.replaceFile", { name: pv.name(s.name) })}
                  title={t("sub.replaceFile", { name: pv.name(s.name) })}
                  disabled={!!replacing}
                  onClick={(e) => {
                    stop(e);
                    replaceTarget.current = s.name;
                    replaceInput.current?.click();
                  }}
                >
                  {replacing === s.name ? <Loader2 size={14} className="animate-spin" /> : <FileUp size={14} />}
                </button>
              ) : (
                <button
                  className="btn-icon"
                  aria-label={t("sub.updateOne", { name: pv.name(s.name) })}
                  title={t("sub.updateOne", { name: pv.name(s.name) })}
                  onClick={(e) => {
                    stop(e);
                    update(s.name);
                  }}
                  disabled={!!updating}
                >
                  {updating === s.name ? <Loader2 size={14} className="animate-spin" /> : <RefreshCw size={14} />}
                </button>
              )}
              <button
                className="btn-icon"
                aria-label={t("sub.edit", { name: pv.name(s.name) })}
                title={t("sub.edit", { name: pv.name(s.name) })}
                onClick={(e) => {
                  stop(e);
                  setEditing(s);
                }}
              >
                <SlidersHorizontal size={14} />
              </button>
              <button
                className="btn-icon"
                aria-label={`Remove ${pv.name(s.name)}`}
                onClick={async (e) => {
                  stop(e);
                  try {
                    toast.ok(pv.text(changeText(await api.removeSubscription(s.name), t), [s.name]));
                    reload();
                    refresh();
                  } catch (err) {
                    toast.fail(err);
                  }
                }}
              >
                <Trash2 size={14} />
              </button>
            </div>
          );
        })}
      </div>
      <input
        ref={replaceInput}
        type="file"
        accept=".yaml,.yml"
        className="hidden"
        aria-label={t("sub.replaceFile", { name: "" })}
        onChange={(e) => {
          const file = e.target.files?.[0];
          e.target.value = "";
          if (file) replaceFile(file);
        }}
      />
      {editing && (
        <SubscriptionEditor
          sub={editing}
          onClose={() => setEditing(undefined)}
          onDone={() => {
            setEditing(undefined);
            reload();
            refresh();
          }}
        />
      )}
      {scope && ovr.data && (
        <OverridesDialog
          scope={scope}
          title={scopeTitle(scope)}
          all={overrides}
          patchFields={ovr.data.patch_fields}
          subs={data?.map((s) => s.name) ?? []}
          onClose={() => setScope(undefined)}
          onChanged={() => {
            ovr.reload();
            reload();
          }}
        />
      )}
      {adding && (
        <AddSubscriptionDialog
          onClose={() => setAdding(false)}
          onDone={() => {
            setAdding(false);
            reload();
            refresh();
          }}
        />
      )}
    </>
  );
}
