import { useEffect, useState } from "react";
import { api, type OverrideConfig as Cfg } from "../api";
import { useT } from "../i18n";
import { useToast } from "./ui";

// Merge/Script overrides, custom rules and rule sets (Clash Verge Rev
// style chain: global first, then per-subscription). Reference design:
// clash-verge-rev/clash-verge-rev (GPL-3.0); FlClash added-rules for
// the custom rules list.
export function OverrideConfig() {
  const { t } = useT();
  const toast = useToast();
  const [cfg, setCfg] = useState<Cfg>();
  const [busy, setBusy] = useState(false);
  useEffect(() => {
    api.overrideConfig().then(setCfg).catch(() => {});
  }, []);
  if (!cfg) return null;
  const set = (patch: Partial<Cfg>) => setCfg({ ...cfg, ...patch });
  const subs = cfg.subscriptions ?? [];
  const setSub = (i: number, patch: Partial<Cfg["subscriptions"][number]>) =>
    set({ subscriptions: subs.map((s, k) => (k === i ? { ...s, ...patch } : s)) });
  const save = async () => {
    setBusy(true);
    try {
      const ch = await api.putOverrideConfig(cfg);
      toast.ok(t("ovc.saved"));
      (ch.warnings ?? []).forEach((w) => toast.fail(new Error(w)));
    } catch (e) {
      toast.fail(e);
    } finally {
      setBusy(false);
    }
  };
  const area = "field w-full font-mono text-[12px] leading-relaxed";
  const block = (
    title: string,
    merge: string,
    mergeOn: boolean,
    script: string,
    scriptOn: boolean,
    onMerge: (v: string) => void,
    onMergeOn: (v: boolean) => void,
    onScript: (v: string) => void,
    onScriptOn: (v: boolean) => void,
  ) => (
    <div className="space-y-2 border-t border-line/60 px-5 py-4 first:border-0">
      <div className="text-[13px] font-medium">{title}</div>
      <label className="flex items-center gap-2 text-[12px] text-muted">
        <input type="checkbox" checked={mergeOn} onChange={(e) => onMergeOn(e.target.checked)} /> {t("ovc.merge")}
      </label>
      <textarea className={area} rows={5} value={merge} onChange={(e) => onMerge(e.target.value)} placeholder={"prepend-rules:\n  - DOMAIN-SUFFIX,example.com,DIRECT"} spellCheck={false} />
      <label className="flex items-center gap-2 text-[12px] text-muted">
        <input type="checkbox" checked={scriptOn} onChange={(e) => onScriptOn(e.target.checked)} /> {t("ovc.script")}
      </label>
      <textarea className={area} rows={5} value={script} onChange={(e) => onScript(e.target.value)} placeholder={"function main(config) {\n  return config;\n}"} spellCheck={false} />
    </div>
  );
  return (
    <section className="card overflow-hidden">
      <div className="px-5 pt-4">
        <div className="text-[14px] font-semibold">{t("ovc.title")}</div>
        <p className="mt-0.5 text-[12px] text-muted">{t("ovc.hint")}</p>
      </div>
      {block(t("ovc.global"), cfg.global_merge, cfg.global_merge_on, cfg.global_script, cfg.global_script_on,
        (v) => set({ global_merge: v }), (v) => set({ global_merge_on: v }),
        (v) => set({ global_script: v }), (v) => set({ global_script_on: v }))}
      {subs.map((s, i) =>
        block(s.name, s.merge, s.merge_on, s.script, s.script_on,
          (v) => setSub(i, { merge: v }), (v) => setSub(i, { merge_on: v }),
          (v) => setSub(i, { script: v }), (v) => setSub(i, { script_on: v })),
      )}
      <div className="space-y-2 border-t border-line/60 px-5 py-4">
        <div className="text-[13px] font-medium">{t("ovc.custom")}</div>
        <p className="text-[12px] text-muted">{t("ovc.customHint")}</p>
        <textarea className={area} rows={4} value={(cfg.custom_rules ?? []).join("\n")}
          onChange={(e) => set({ custom_rules: e.target.value.split("\n").map((x) => x.trim()).filter(Boolean) })} spellCheck={false} />
        <div className="text-[13px] font-medium">{t("ovc.rulesets")}</div>
        <p className="text-[12px] text-muted">{t("ovc.rulesetsHint")}</p>
        <textarea className={area} rows={3} value={(cfg.rule_sets ?? []).map((r) => `${r.name},${r.url}`).join("\n")}
          onChange={(e) => set({ rule_sets: e.target.value.split("\n").map((x) => x.trim()).filter(Boolean).map((line) => {
            const i = line.indexOf(",");
            return { name: line.slice(0, i).trim(), url: line.slice(i + 1).trim(), format: "list" };
          }) })} spellCheck={false} />
        <button className="btn-primary" disabled={busy} onClick={save}>{t("ovc.save")}</button>
      </div>
    </section>
  );
}
