import { useCallback, useEffect, useRef, useState } from "react";
import { PlanBar, urgent } from "../components/SubPlan";
import { ArrowDown, ArrowUp, BarChart3, Check, ChevronRight, ClipboardPaste, Cpu, FileCode2, Pause, Globe2, Loader2, MemoryStick, Pencil, Play, Plus, Power, RefreshCw, Rss, Stethoscope, Trash2, Waves, Zap } from "lucide-react";
import { api, type Diagnosis, type ExitInfo, type Probe, type Subscription, type SiteResult } from "../api";
import { goTo, useApp, useTraffic } from "../state";
import { useT } from "../i18n";
import { bytes, speed } from "../format";
import { placeOf, qualityOf } from "../region";
import { autoMember, currentNode, mainGroup } from "../simple";
import { Modal, Switch, usePoll, useToast } from "../components/ui";
import { reasonText } from "../errors";
import { ElevateBanner, EnhancedSwitch, HelperStaleBanner, needsManualHelper } from "../components/Enhanced";
import { Spark } from "../components/Spark";
import { Flag } from "../components/Flag";
import { AddSubscriptionDialog, ImportDialog } from "../components/dialogs";
import { MigrationDialog } from "../components/MigrationDialog";
import { Onboarding } from "../components/Onboarding";
import { setGuideState, showGuide } from "../onboarding";
import { AppIcon } from "../components/AppIcon";
import { usePrivacy } from "../privacy";
import { proxyAddresses } from "../systemProxy";

export default function Home() {
  const pv = usePrivacy();
  const { status, refresh, delays, regions } = useApp();
  const traffic = useTraffic();
  const subs = usePoll(api.subscriptions, 30000, !status?.nodes).data;
  const { t, lang } = useT();
  const toast = useToast();
  const [busy, setBusy] = useState(false);
  const [dialog, setDialog] = useState<"import" | "sub" | "migration">();
  const [subURL, setSubURL] = useState("");
  const [, setGuideTick] = useState(0);
  // A server's service (`linker server install`) has no enhanced mode.
  const [server, setServer] = useState(false);
  useEffect(() => {
    api.appInfo().then((v) => setServer(!!v?.server));
  }, []);
  // The mode to return to after a pause (smart or everything).
  const [lastMode, setLastMode] = useState(() => {
    try {
      return localStorage.getItem("linker.lastMode") === "global" ? "global" : "rule";
    } catch {
      return "rule";
    }
  });
  const liveMode = status?.mode;
  useEffect(() => {
    if (liveMode === "rule" || liveMode === "global") {
      setLastMode(liveMode);
      try {
        localStorage.setItem("linker.lastMode", liveMode);
      } catch {
        /* fine without it */
      }
    }
  }, [liveMode]);
  if (!status) return null;
  const xrayTUNUnavailable = status.core === "xray" && !status.xray_tun_available;
  const concordTUNUnavailable = status.core === "concord";
  const tunUnavailable = xrayTUNUnavailable || concordTUNUnavailable;
  const tunUnavailableHint = concordTUNUnavailable ? "set.core.concordHint" : "set.core.xrayHint";
  const on = status.running;
  const paused = on && status.mode === "direct";
  const active = on && !paused;
  const node = currentNode(status);
  const group = mainGroup(status);
  const isAuto = group && autoMember(status) === group.selected;
  // DIRECT is no line at all: say so instead of naming a place.
  const direct = node === "DIRECT";
  const place = node && !direct ? placeOf(node, lang, regions[node]?.country, regions[node]?.city) : undefined;
  // A busy port with a free one next to it: one click moves Linker there.
  const issue = status.start_issue;
  const movable = issue?.setting === "listen" || issue?.setting === "socks_listen" || issue?.setting === "http_listen";
  const freeListen = !status.running && issue?.reason === "port_in_use" && movable ? issue.free_listen : undefined;
  const useFreePort = async () => {
    if (!freeListen || !issue) return;
    setBusy(true);
    try {
      await api.patchSettings({ [issue.setting]: freeListen });
      await api.start(true);
      toast.ok(t("home.movedPort", { addr: pv.text(freeListen) }));
    } catch (e) {
      toast.fail(e);
    } finally {
      setBusy(false);
      refresh();
    }
  };
  const startError = !status.running && status.last_error ? reasonText(status.last_error_code, status.last_error_args, status.last_error, t) ?? { text: status.last_error, raw: status.last_error, hint: undefined } : undefined;
  const d = node ? delays[node] : undefined;
  const q = qualityOf(d?.ms, d?.error);

  // The big button pauses and resumes: Linker stays on (its port keeps
  // answering, so apps set to use it keep working), and only stops using
  // locations. Turning Linker off entirely is in the menu bar.
  const toggle = async () => {
    setBusy(true);
    try {
      if (active) {
        await api.setMode("direct");
        toast.ok(t("home.pausedToast"));
      } else if (paused) {
        await api.setMode(lastMode);
        toast.ok(t("home.resumedToast"));
      } else {
        const ch = await api.start(true);
        if (status.mode === "direct") await api.setMode(lastMode);
        const proxied = !ch.warnings?.some((w) => w.startsWith("system proxy"));
        toast.ok(proxied ? t("home.onToast") : t("ov.startedNoProxy", { addr: pv.text(status.listen) }));
      }
    } catch (e) {
      toast.fail(e);
    } finally {
      setBusy(false);
      refresh();
    }
  };

  // Stop disconnects entirely (core off, system proxy restored)
  // without quitting the app; Turn on reconnects.
  const stop = async () => {
    setBusy(true);
    try {
      await api.stop();
      toast.ok(t("home.stoppedToast"));
    } catch (e) {
      toast.fail(e);
    } finally {
      setBusy(false);
      refresh();
    }
  };

  const setMode = async (m: string) => {
    try {
      await api.setMode(m);
      refresh();
    } catch (e) {
      toast.fail(e);
    }
  };

  if (showGuide(status)) {
    return (
      <Onboarding
        onExit={(state) => {
          setGuideState(state);
          setGuideTick((n) => n + 1);
        }}
      />
    );
  }

  if (status.nodes === 0) {
    return (
      <div className="flex flex-1 flex-col items-center justify-center px-10 pb-16 text-center">
        <div className="drag absolute inset-x-0 top-0 h-10" />
        <div className="flex h-20 w-20 items-center justify-center rounded-full bg-soft/30 text-accent">
          <Power size={34} strokeWidth={2.2} />
        </div>
        <h1 className="mt-6 text-[26px] font-semibold tracking-tight">{t("home.welcome")}</h1>
        <p className="mt-2 max-w-md text-[15px] leading-relaxed text-muted">{t("home.welcomeBody")}</p>
        <div className="mt-8 flex gap-3">
          <button className="btn-primary h-10 px-5 text-[15px]" onClick={() => setDialog("import")}>
            <ClipboardPaste size={15} /> {t("home.pasteLink")}
          </button>
          <button className="btn-ghost h-10 px-5 text-[15px]" onClick={() => setDialog("sub")}>
            <Rss size={15} /> {t("home.addSub")}
          </button>
        </div>
        <button className="mt-3 inline-flex items-center gap-1.5 text-[14px] text-accent2 hover:underline" onClick={() => setDialog("import")}>
          <FileCode2 size={14} /> {t("home.importClash")}
        </button>
        <p className="mt-6 text-[13px] text-muted">{t("home.welcomeHint")}</p>
        <button className="mt-4 text-[14px] text-accent2 hover:underline" onClick={() => setDialog("migration")}>{t("migration.entry")}</button>
        {dialog === "import" && <ImportDialog onClose={() => setDialog(undefined)} onDone={() => (setDialog(undefined), refresh())} onSubscribe={(u) => (setSubURL(u), setDialog("sub"))} />}
        {dialog === "sub" && <AddSubscriptionDialog initialURL={subURL} onClose={() => (setDialog(undefined), setSubURL(""))} onDone={() => (setDialog(undefined), setSubURL(""), refresh())} />}
        {dialog === "migration" && <MigrationDialog onClose={() => setDialog(undefined)} onDone={() => {setDialog(undefined);refresh();}} />}
      </div>
    );
  }

  const qualityText = { great: t("q.great"), ok: t("q.ok"), slow: t("q.slow"), down: t("q.down"), unknown: t("q.unknown") }[q];
  const qualityTone = { great: "text-good", ok: "text-warn", slow: "text-bad", down: "text-bad", unknown: "text-muted" }[q];
  const modes = [
    { value: "rule", label: t("home.mode.smart"), body: t("home.mode.smartBody") },
    { value: "global", label: t("home.mode.allShort"), body: t("home.mode.allBody") },
    { value: "direct", label: t("home.mode.pause"), body: t("home.mode.pauseBody") },
  ];
  const mode = modes.find((m) => m.value === status.mode) ?? modes[0];

  const proxy = proxyAddresses(status);
  const actionLabel = t(active ? "home.pause" : paused ? "home.resume" : "home.turnOn");
  const action = (
    <button className="dash-action" onClick={toggle} disabled={busy} aria-label={actionLabel} title={actionLabel}>
      {busy ? <Loader2 className="animate-spin" /> : active ? <Pause fill="currentColor" /> : <Play fill="currentColor" />}
    </button>
  );
  const toggleSysProxy = async (v: boolean) => {
    try { await api.systemProxy(v); refresh(); } catch (e) { toast.fail(e); }
  };
  return (
    <div className="page-scroll flex min-h-0 flex-1 flex-col overflow-y-auto">
      <div className="drag h-2 shrink-0" />
      <div className="mx-auto flex w-full dashboard max-w-[1500px] flex-col gap-4 px-6 pb-8 pt-1">
        <HelperStaleBanner />
        <div className="flex items-center gap-4">
          <h1 className="text-[28px] font-semibold tracking-tight">{t("home.dashboard")}</h1>
          <div className="ml-auto">
            {!on ? (
              <button className="btn-primary h-11 px-6 text-[15px] font-semibold shadow-card" onClick={toggle} disabled={busy}>
                {busy ? <Loader2 size={16} className="animate-spin" /> : <Power size={16} />} {t("home.turnOn")}
              </button>
            ) : (
              <button className="btn-ghost h-11 px-6 text-[15px] font-semibold" onClick={stop} disabled={busy} data-home-stop>
                {busy ? <Loader2 size={16} className="animate-spin" /> : <Power size={16} />} {t("home.stop")}
              </button>
            )}
          </div>
        </div>
        {(startError || freeListen) && !on && (
          <p className="flex items-center gap-2 text-[14px]">
            {startError && <span className="text-bad" title={pv.text(startError.raw)}>{pv.text(startError.text)}{startError.hint && !freeListen && <span className="ml-1 text-muted">{pv.text(startError.hint)}</span>}</span>}
            {issue?.reason === "port_in_use" && issue.holder_pid ? <span className="text-muted" data-port-holder>{issue.holder_linker ? t("home.portHolderLinker", { pid: issue.holder_pid }) : t("home.portHolder", { name: issue.holder_name ? pv.name(issue.holder_name) : "?", pid: issue.holder_pid })}</span> : null}
            {freeListen && <button className="btn-ghost h-7 px-2.5 text-[13px]" disabled={busy} onClick={useFreePort}>{t("home.useFreePort", { port: freeListen.split(":").pop() ?? freeListen })}</button>}
          </p>
        )}
        <div className="dash-grid">
          <ExitCard
            action={action}
            node={active && !direct && node && node !== "REJECT" ? node : ""}
            label={direct ? t("home.noLine") : (node && status.nicknames?.[node]) || place?.label ? pv.name((node && status.nicknames?.[node]) || place?.label || "") : "—"}
            sub={direct ? t("home.noLineHint") : isAuto ? t("home.auto") : undefined}
            ms={d?.ms}
            active={active}
            startedAt={on ? status.started_at : undefined}
            pickLine={active && (direct || q === "down") ? t(direct ? "home.pickLine" : "home.switchLine") : undefined}
          />
          {(["up", "down"] as const).map((dir) => {
            const upload = dir === "up";
            const Icon = upload ? ArrowUp : ArrowDown;
            const rate = on && traffic ? speed((upload ? traffic.up_bps : traffic.down_bps) ?? 0) : "—";
            const [amount, unit] = rate.split(" ");
            return (
              <section key={dir} className="card speed-card" data-direction={dir}>
                <h2><Icon size={18} />{t(upload ? "ov.upload" : "ov.download")}</h2>
                <div className="mt-2 tabular-nums"><strong>{amount}</strong> <span className="text-sm text-muted">{unit}</span></div>
                <div className="text-[13px] text-muted">{t("home.trafficStats")} · {traffic ? bytes((upload ? traffic.up_total : traffic.down_total) ?? 0) : "—"}</div>
                <div className="mt-auto pt-3"><Spark channel={dir} history={on ? traffic?.history ?? [] : []} height={62} id={"speed-" + dir} /></div>
              </section>
            );
          })}
          <section className="card dash-mode flex flex-col justify-center p-4">
              <div className="flex flex-wrap items-center gap-2" data-outbound-pills>
                <span className="mr-auto text-[15px] font-semibold">{t("home.outbound")}</span>
                {modes.map((m) => (
                  <button
                    key={m.value}
                    onClick={() => setMode(m.value)}
                    aria-current={mode.value === m.value ? "true" : undefined}
                    title={m.body}
                    className={`rounded-full px-4 py-1.5 text-[14px] font-medium transition-colors ${
                      mode.value === m.value ? "bg-accent text-bg" : "bg-fg/[0.06] text-muted hover:bg-fg/[0.1] hover:text-fg"
                    }`}
                  >
                    {m.label}
                  </button>
                ))}
              </div>
              {status.network_policy && <button className="mt-2 self-start text-left text-[12.5px] text-accent2 hover:underline" onClick={() => goTo("settings")}>{t("home.byNetwork", { name: pv.name(status.network_policy) })}</button>}
            </section>
            <section className="card dash-switch flex flex-col justify-center p-4" data-sysproxy-card>
              <div className="flex items-center gap-2 text-[15px] font-semibold"><Globe2 size={16} />{t("ov.sysproxy")}</div>
              <div className="mt-1 flex items-center justify-between gap-3">
                <span className="text-[13px] text-muted"><span className="font-mono tabular-nums">{pv.text(proxy.local)}</span></span>
                <Switch label={t("ov.sysproxy")} on={proxy.on} disabled={!status.system_proxy || !status.running} onChange={toggleSysProxy} />
              </div>
              {proxy.external && <div className="mt-2 break-all text-[13px] text-muted">{t("home.otherProxy", { addr: pv.text(proxy.active) })}</div>}
            </section>
            {!server && (
              <section className="card dash-switch flex flex-col justify-center p-4" title={t(tunUnavailable ? tunUnavailableHint : status.helper_setup ? "tun.hintManual" : "tun.hint")}>
                <div className="flex items-center gap-2 text-[15px] font-semibold"><Waves size={16} />{t("tun.title")}</div>
                <div className="mt-1 flex items-center justify-between gap-3">
                  <span className="text-[13px] text-muted">{tunUnavailable ? t(tunUnavailableHint) : needsManualHelper(status) ? <button className="text-left text-accent2 hover:underline" onClick={() => goTo("settings")}>{t("tun.manualShort")}</button> : t("tun.short")}</span>
                  {tunUnavailable ? <Switch label={t("tun.title")} on={false} disabled onChange={() => {}} /> : <EnhancedSwitch />}
                </div>
              </section>
            )}
        </div>
        <div className="dash-info flex flex-wrap items-center gap-2 text-[13px] text-muted">
              <span>{paused ? t("home.pausedBodyMode") : on ? (direct ? t("home.usingDirect") : place ? t("home.using", { place: isAuto ? t("home.autoPlace", { place: pv.name(place.place) }) : pv.name(place.place) }) : t("home.usingUnknown")) : t("home.tapToConnect")}</span>
              {active && !direct && <span className={`rounded-full bg-fg/[0.05] px-2.5 py-0.5 text-[13px] font-semibold ${qualityTone}`}>{qualityText}{d?.ms ? ` · ${d.ms} ms` : ""}</span>}
        </div>
        <div className="dash-grid dash-details">
          <CoreInfo />
          <PlanSummary subs={subs} />
          <SiteTest on={on} mode={status.mode} />
          <MemoryCard />
        </div>
        <div className="dash-lists grid h-[228px] shrink-0 grid-cols-[1.55fr_1fr] gap-4">
          <OnlineApps />
          <GroupSummary />
        </div>
        <div className="grid shrink-0 grid-cols-1 gap-4 min-[960px]:grid-cols-3">
          <LanCard on={on} />
          <section className="card flex flex-col p-6">
            <div className="flex items-center justify-between text-[17px] font-semibold">
              <span className="flex items-center gap-2"><BarChart3 size={16} />{t("home.trafficStats")}</span>
              <button className="flex items-center text-[13px] font-normal text-accent2 hover:underline" onClick={() => goTo("stats")}>{t("home.usage")} <ChevronRight size={14} /></button>
            </div>
            <div className="mt-4 space-y-3 text-[15px]">
              <div className="flex items-center justify-between"><span className="flex items-center gap-1.5 text-muted"><ArrowUp size={12} />{t("ov.upload")}</span><span className="font-mono tabular-nums">{traffic ? bytes(traffic.up_total ?? 0) : "—"}</span></div>
              <div className="flex items-center justify-between"><span className="flex items-center gap-1.5 text-muted"><ArrowDown size={12} />{t("ov.download")}</span><span className="font-mono tabular-nums">{traffic ? bytes(traffic.down_total ?? 0) : "—"}</span></div>
              <div className="flex items-center justify-between"><span className="text-muted">{t("net.activeConns")}</span><span className="font-mono tabular-nums">{on && traffic ? traffic.connections : "—"}</span></div>
            </div>
          </section>
          <Fastest />
        </div>
        {status.core !== "xray" && status.core !== "concord" && <ElevateBanner />}
        <NetCheck on={on} lineDown={active && !direct && q === "down"} />

        <Stats subs={subs} />
      </div>
    </div>
  );
}

// SplitStats fills the outbound card: how this session's requests split
// between the line, direct and blocked (A), and the latest connections
// (B). Both come from the real request history (GET /v1/requests);
// collapsed rows count for their repeats.
function SplitStats({ on }: { on: boolean }) {
  const pv = usePrivacy();
  const { t } = useT();
  const reqs = usePoll(() => api.requests({ limit: 1000, collapse: true }), 5000, !on).data?.requests ?? [];
  const counts = { proxy: 0, direct: 0, reject: 0 };
  for (const r of reqs) if (r.via) counts[r.via] += r.count ?? 1;
  const total = counts.proxy + counts.direct + counts.reject;
  const pct = (n: number) => (total ? Math.round((n / total) * 100) : 0);
  const parts = [
    { key: "proxy", label: t("home.site.viaProxy"), n: counts.proxy, bar: "bg-accent2", dot: "bg-accent2" },
    { key: "direct", label: t("home.site.viaDirect"), n: counts.direct, bar: "bg-good", dot: "bg-good" },
    { key: "reject", label: t("home.site.viaReject"), n: counts.reject, bar: "bg-bad", dot: "bg-bad" },
  ];
  const seen = new Set<string>();
  const recent = reqs.filter((r) => r.host && !seen.has(r.host) && seen.add(r.host)).slice(0, 3);
  return (
    <div className="mt-5 border-t border-line/70 pt-4" data-split-stats>
      <div className="text-[13px] font-semibold text-muted">{t("home.split.title")}</div>
      {total === 0 ? (
        <p className="mt-2 text-[12.5px] leading-snug text-muted">{t("home.split.empty")}</p>
      ) : (
        <>
          <div className="mt-2.5 flex h-2 overflow-hidden rounded-full bg-fg/[0.06]" aria-hidden>
            {parts.filter((x) => x.n > 0).map((x) => (
              <span key={x.key} className={x.bar} style={{ width: `${(x.n / total) * 100}%` }} />
            ))}
          </div>
          <div className="mt-2 flex flex-wrap gap-x-4 gap-y-1 text-[12.5px] text-muted">
            {parts.map((x) => (
              <span key={x.key} className="flex items-center gap-1.5">
                <span className={`h-2 w-2 rounded-full ${x.dot}`} aria-hidden />
                {x.label} <span className="font-mono tabular-nums text-fg">{pct(x.n)}%</span>
                <span className="font-mono tabular-nums">· {x.n}</span>
              </span>
            ))}
          </div>
        </>
      )}
      <div className="mt-4 flex items-center justify-between">
        <span className="text-[13px] font-semibold text-muted">{t("home.split.recent")}</span>
        <button className="flex items-center text-[12.5px] text-accent2 hover:underline" onClick={() => goTo("requests")}>
          {t("home.split.all")} <ChevronRight size={13} />
        </button>
      </div>
      <div className="mt-1">
        {recent.length === 0 && <p className="py-1 text-[12.5px] text-muted">{t("home.split.empty")}</p>}
        {recent.map((r) => (
          <div key={r.id} className="flex items-center gap-2 py-1.5 text-[13px]" data-split-recent={r.host}>
            <span className="min-w-0 flex-1 truncate font-mono text-[12.5px]">{pv.host(r.host)}</span>
            {r.via && (
              <span className={`shrink-0 rounded px-1.5 py-px text-[11px] font-medium ${r.via === "direct" ? "bg-good/15 text-good" : r.via === "reject" ? "bg-bad/15 text-bad" : "bg-accent2/15 text-accent2"}`}>
                {r.via === "direct" ? t("home.site.viaDirect") : r.via === "reject" ? t("home.site.viaReject") : t("home.site.viaProxy")}
              </span>
            )}
            <span className="shrink-0 font-mono tabular-nums text-muted">{bytes((r.upload ?? 0) + (r.download ?? 0))}</span>
          </div>
        ))}
      </div>
    </div>
  );
}

// Fastest: the quickest lines right now. Clicking a line switches the
// main group to it, same as choosing it on the Locations page.
function Fastest() {
  const pv = usePrivacy();
  const { status, delays, regions, refresh, runTest, testing } = useApp();
  const { t, lang } = useT();
  const toast = useToast();
  const [switching, setSwitching] = useState<string>();
  const group = mainGroup(status);
  const testNames = (group?.members ?? []).filter((m) => m !== "DIRECT" && m !== "REJECT");
  const retesting = testNames.some((m) => testing.has(m));
  const lines = (group?.members ?? [])
    .filter((m) => delays[m]?.ms && !delays[m]?.error)
    .sort((a, b) => (delays[a]?.ms ?? 0) - (delays[b]?.ms ?? 0));
  const choose = async (m: string) => {
    if (!group || group.selected === m || switching) return;
    setSwitching(m);
    try {
      await api.select(group.name, m);
      refresh();
      toast.ok(t("loc.switched", { place: pv.name(placeOf(m, lang, regions[m]?.country, regions[m]?.city).place) }));
    } catch (e) {
      toast.fail(e);
    } finally {
      setSwitching(undefined);
    }
  };
  return (
    <section className="card flex max-h-[350px] min-h-0 flex-col p-4">
      <div className="flex items-center justify-between text-[13px] text-muted">
        {t("home.fastest")}
        <span className="flex items-center gap-3">
          <button
            className="flex items-center gap-1 text-accent2 hover:underline disabled:cursor-not-allowed disabled:opacity-50 disabled:no-underline"
            disabled={!status?.running || testNames.length === 0 || retesting}
            title={t("home.fastestRefresh")}
            data-fastest-refresh
            onClick={() => runTest(testNames).catch(toast.fail)}
          >
            <RefreshCw size={13} className={retesting ? "animate-spin" : ""} />
            {t("home.fastestRefresh")}
          </button>
          <button className="flex items-center text-accent2 hover:underline" onClick={() => goTo("locations")}>
            {t("home.all")} <ChevronRight size={14} />
          </button>
        </span>
      </div>
      <div className="mt-2 min-h-0 flex-1 overflow-y-auto pr-1">
        {lines.length === 0 && <p className="pt-2 text-[13px] text-muted">{t("home.fastestEmpty")}</p>}
        {lines.map((m) => {
          const p = placeOf(m, lang, regions[m]?.country, regions[m]?.city);
          const active = group?.selected === m;
          const busy = switching === m;
          return (
            <button
              key={m}
              onClick={() => choose(m)}
              disabled={!!switching}
              aria-current={active ? "true" : undefined}
              title={active ? t("loc.current") : t("home.fastestSwitch", { place: pv.name(p.place) })}
              data-fastest-line={m}
              className={`flex h-[42px] w-full items-center gap-3 rounded-xl px-2.5 text-left transition-colors ${
                active ? "bg-accent/[0.12] font-semibold" : "hover:bg-fg/[0.05]"
              } ${switching && !busy ? "opacity-60" : ""}`}
            >
              {!pv.privacy && <Flag code={p.code} size={18} />}
              <span className="min-w-0 flex-1 truncate text-[14px]">{pv.name(status?.nicknames?.[m] || p.label)}</span>
              {active && <Check size={14} className="shrink-0 text-accent2" aria-label={t("loc.current")} />}
              {busy && <Loader2 size={14} className="shrink-0 animate-spin text-accent2" />}
              <span className="shrink-0 text-[12.5px] text-muted">{pv.name(p.place)}</span>
              <span className={`w-16 shrink-0 text-right font-mono text-[13px] font-semibold tabular-nums ${(delays[m]?.ms ?? 999) < 150 ? "text-good" : (delays[m]?.ms ?? 999) < 300 ? "text-warn" : "text-bad"}`}>{delays[m]?.ms} ms</span>
            </button>
          );
        })}
      </div>
    </section>
  );
}

// Show the active plan here. Stats below still highlights the most urgent plan.
function PlanSummary({ subs }: { subs?: Subscription[] }) {
  const { t } = useT();
  const pv = usePrivacy();
  const plan = subs?.find((s) => s.active);
  const nodes = plan?.nodes ?? subs?.reduce((n, sub) => n + sub.nodes, 0);
  return (
    <section className="card p-4">
      <button className="flex w-full items-center gap-2 font-semibold" onClick={() => goTo("subscriptions")}>
        <Rss size={16} />{t("nav.subscriptions")}<ChevronRight size={16} className="ml-auto" />
      </button>
      <div className="my-3 truncate text-[18px] font-semibold">{plan ? pv.name(plan.name) : (subs?.length ?? "—") + " " + t("home.stat.subs", { n: subs?.length ?? "—" })}</div>
      {plan?.usage ? <PlanBar usage={plan.usage} compact /> : <span className="text-sm text-muted">{nodes ?? "—"} {t("home.stat.nodes", { n: nodes ?? "—" })}</span>}
    </section>
  );
}

function GroupSummary() {
  const { status } = useApp();
  const { t } = useT();
  const pv = usePrivacy();
  return (
    <section className="card flex min-h-0 flex-col p-4">
      <button className="flex items-center gap-2 font-semibold" onClick={() => goTo("policies")}>
        <Globe2 size={16} />{t("nav.policies")}<ChevronRight size={16} />
      </button>
      <div className="mt-2 min-h-0 space-y-1.5 overflow-y-auto">
        {(status?.groups ?? []).map((g) => (
          <button key={g.name} className="flex w-full items-center gap-2 rounded-xl bg-fg/[0.04] px-3 py-2.5 text-sm hover:bg-accent/10" onClick={() => goTo("policies")}>
            <span className="flex-1 truncate text-left font-medium">{pv.name(g.name)}</span>
            <span className="max-w-[48%] truncate text-muted">{pv.name(g.now || g.selected || "—")}</span>
            <ChevronRight size={14} />
          </button>
        ))}
        {!status?.groups?.length && <span className="text-muted">—</span>}
      </div>
    </section>
  );
}

// OnlineApps: apps using the network now and where they go.
function OnlineApps() {
  const pv = usePrivacy();
  const { regions } = useApp();
  const { t, lang } = useT();
  const apps = (usePoll(api.apps, 5000).data?.apps ?? [])
    .filter((a) => !a.background)
    .sort((a, b) => Date.parse(b.last_seen) - Date.parse(a.last_seen));
  return (
    <section className="card flex min-h-0 flex-col p-4">
      <div className="flex items-center justify-between font-semibold">
        {t("home.onlineApps")}
        <button className="flex items-center text-accent2 hover:underline" onClick={() => goTo("apps")}>
          {t("home.all")} <ChevronRight size={14} />
        </button>
      </div>
      <div className="mt-2 min-h-0 flex-1 overflow-y-auto pr-1">
        {apps.length === 0 && <p className="pt-2 text-[13px] text-muted">{t("apps.emptyOn")}</p>}
        {apps.map((a) => {
          const p = a.via && a.via !== "DIRECT" ? placeOf(a.via, lang, regions[a.via]?.country, regions[a.via]?.city) : undefined;
          return (
            <div key={a.path} className="flex h-[42px] items-center gap-3 px-2">
              <AppIcon app={a} size={24} />
              <span className="min-w-0 flex-1 truncate text-[14px]">{pv.name(a.name)}</span>
              <span className="min-w-0 flex-1 truncate text-[13px] text-muted">{pv.host(a.last_host || "")}</span>
              <span className="flex max-w-[32%] truncate items-center gap-1.5 text-[12.5px] text-muted">
                {p && !pv.privacy ? <Flag code={p.code} size={14} /> : null}
                {p ? pv.name(p.place) : a.via ? t("apps.viaDirect") : ""}
              </span>
            </div>
          );
        })}
      </div>
    </section>
  );
}

// Stats: subscriptions, nodes, countries and apps at a glance.
function Stats({ subs }: { subs?: Subscription[] }) {
  const pv = usePrivacy();
  const { status, regions } = useApp();
  const { t, lang } = useT();
  const plan = urgent(subs);
  const apps = usePoll(api.apps, 10000).data?.apps.filter((a) => !a.background);
  const group = mainGroup(status);
  const nodes = (group?.members ?? []).filter((m) => m !== "DIRECT" && m !== "REJECT" && !status?.groups?.some((g) => g.name === m));
  const counts = new Map<string, number>();
  let unknown = 0;
  let dead = 0;
  for (const n of nodes) {
    const c = regions[n]?.country?.toUpperCase();
    if (c) counts.set(c, (counts.get(c) ?? 0) + 1);
    else if (regions[n]?.error) dead++;
    else unknown++;
  }
  const countries = [...counts.entries()].sort((a, b) => b[1] - a[1]);
  const tiles = [
    { label: t("home.stat.subs", { n: subs?.length ?? "—" }), value: subs?.length ?? "—", page: "subscriptions" },
    { label: t("home.stat.nodes", { n: status?.nodes ?? nodes.length }), value: status?.nodes ?? nodes.length, page: "locations" },
    { label: t("home.stat.countries", { n: countries.length }), value: countries.length, page: "locations" },
    { label: t("home.stat.apps", { n: apps?.length ?? "—" }), value: apps?.length ?? "—", page: "apps" },
  ];
  const shown = countries.slice(0, 8);
  return (
    <section className="card shrink-0 p-4">
      <div className="grid grid-cols-4 gap-3">
        {tiles.map((x) => (
          <button key={x.label} onClick={() => goTo(x.page)} className="flex items-baseline gap-2 rounded-lg bg-fg/[0.035] px-3.5 py-2.5 text-left transition-colors hover:bg-fg/[0.06]">
            <span className="font-mono text-[20px] font-semibold tabular-nums">{x.value}</span>
            <span className="truncate text-[13px] text-muted">{x.label}</span>
          </button>
        ))}
      </div>
      {plan?.usage && (
        <button onClick={() => goTo("subscriptions")} className="mt-3 block w-full rounded-lg px-1 text-left transition-colors hover:bg-fg/[0.03]" title={pv.name(plan.name)}>
          <div className="text-[13px] text-muted">{t("plan.of", { name: pv.name(plan.name) })}</div>
          <PlanBar usage={plan.usage} compact />
        </button>
      )}
      {countries.length > 0 && (
        <div className="mt-3 flex flex-wrap items-center gap-1.5 overflow-hidden" style={{ maxHeight: 30 }}>
          {shown.map(([code, n]) => (
            <button
              key={code}
              onClick={() => goTo("locations")}
              className="flex items-center gap-1.5 rounded-full bg-fg/[0.04] py-1 pl-2 pr-2.5 text-[13px] transition-colors hover:bg-fg/[0.07]"
            >
              {!pv.privacy && <Flag code={code} size={14} />}
              <span>{pv.name(placeOf(code, lang, code).place)}</span>
              <span className="tabular-nums text-muted">{n}</span>
            </button>
          ))}
          {countries.length > shown.length && <span className="px-1 text-[13px] text-muted">+{countries.length - shown.length}</span>}
          {dead > 0 && (
            <button className="px-1 text-[13px] text-muted hover:text-fg" onClick={() => goTo("locations")}>
              {t("home.stat.dead", { n: dead })}
            </button>
          )}
          {unknown > 0 && <span className="px-1 text-[13px] text-muted">{t("home.stat.unknown", { n: unknown })}</span>}
        </div>
      )}
    </section>
  );
}

// The last check survives leaving the page.
let lastCheck: Diagnosis | undefined;

// NetCheck tells whether slowness comes from this computer's own network
// (Wi-Fi, mobile data) or from the node, so people know what to change.
function NetCheck({ on, lineDown }: { on: boolean; lineDown?: boolean }) {
  const { t } = useT();
  const traffic = useTraffic();
  const [d, setD] = useState<Diagnosis | undefined>(lastCheck);
  const [busy, setBusy] = useState(false);
  const run = useCallback(async () => {
    setBusy(true);
    try {
      lastCheck = await api.diagnose();
      setD(lastCheck);
    } catch {
      /* the next run will try again */
    } finally {
      setBusy(false);
    }
  }, []);
  useEffect(() => {
    if (!on) return;
    const stale = !lastCheck || Date.now() - Date.parse(lastCheck.checked_at) > 60_000;
    if (stale) run();
    const id = setInterval(() => document.visibilityState !== "hidden" && run(), 90_000);
    return () => clearInterval(id);
  }, [on, run]);

  // The current line answering nothing at all is not "unstable": say it is
  // down, whether the check found it or the home page's speed test did.
  const lineGone = !!d?.line && d.line.samples > 0 && d.line.lost >= d.line.samples;
  const verdict = d && (lineDown || lineGone) && d.verdict !== "offline" ? "lineDown" : d?.verdict;
  const good = verdict === "ok" || verdict === "off";
  const tone = !d ? "text-muted" : good ? "text-good" : verdict === "line" ? "text-warn" : "text-bad";
  const dot = !d ? "bg-fg/20" : good ? "bg-good" : verdict === "line" ? "bg-warn" : "bg-bad";
  const stat = (label: string, p?: Probe, down?: boolean) => {
    if (!p && !down) return null;
    const gone = down || (!!p && p.samples > 0 && p.lost >= p.samples);
    return (
      <div className="min-w-0" title={t(`net.vb.${verdict ?? "ok"}` as "net.vb.ok")}>
        <div className="flex items-baseline justify-between gap-2">
          <span className="truncate">{label}</span>
          <span className={`shrink-0 tabular-nums ${gone || p?.bad ? "text-bad" : "text-fg"}`}>
            {gone ? t("net.noReply") : p?.avg_ms !== undefined ? t("net.ms", { ms: p.avg_ms }) : t("net.notMeasured")}
          </span>
        </div>
        {p && p.samples > 0 && !gone && p.avg_ms !== undefined && <div className="truncate text-[11.5px]">{t("net.detail", { j: p.jitter_ms ?? 0, lost: p.lost, n: p.samples })}</div>}
      </div>
    );
  };
  return (
    <section className="card flex flex-col p-4">
      <div className="flex items-center justify-between text-[13px] text-muted">
        <span className="flex items-center gap-1.5">
          <Stethoscope size={13} /> {t("net.title")}
        </span>
        <button className="flex items-center gap-1 text-accent2 hover:underline disabled:opacity-50" onClick={run} disabled={busy}>
          <RefreshCw size={11} className={busy ? "animate-spin" : ""} /> {t("net.again")}
        </button>
      </div>
      <div className="mt-2.5 flex items-center gap-2 text-[15px] font-semibold">
        <span className={`h-2 w-2 shrink-0 rounded-full ${dot}`} />
        <span className={`truncate ${tone}`}>{d ? t(`net.v.${verdict}` as "net.v.ok") : busy ? t("net.checking") : t("net.short")}</span>
      </div>
      {d ? (
        <div className="mt-1.5 space-y-0.5 text-[12.5px] text-muted">
          {stat(t("net.localShort"), d.local)}
          {stat(t("net.line"), d.line, verdict === "lineDown")}
          {on && traffic && (
            <div className="flex items-baseline justify-between gap-2" data-active-conns>
              <span className="truncate">{t("net.activeConns")}</span>
              <span className="shrink-0 tabular-nums text-fg">{traffic.connections}</span>
            </div>
          )}
        </div>
      ) : (
        <p className="mt-1.5 text-[12.5px] leading-snug text-muted">{t("net.body")}</p>
      )}
    </section>
  );
}

// The exit IP shown masked: the same shape for every address, so a
// screenshot gives nothing away (not even the address's length).
export function maskIP(ip: string) {
  return ip.includes(":") ? "••••:••••:••••::••••" : "•••.•••.•••.•••";
}

// ExitCard: the current line and where its traffic leaves the internet
// (GET /v1/exit-info): exit address, the kind of network it leaves from
// (home broadband, a proxy provider, mobile, a datacenter) and a quality
// grade. With no line in use it shows the direct exit instead. Privacy
// mode masks the address, operator and place. Anything the check has not
// measured reads as unknown rather than guessed.
function ExitCard({ action, node, label, sub, ms, active, startedAt, pickLine }: { action: React.ReactNode; node: string; label: string; sub?: string; ms?: number; active: boolean; startedAt?: string; pickLine?: string }) {
  const pv = usePrivacy();
  const { t, lang } = useT();
  const hidden = pv.privacy;
  const { status } = useApp();
  const [info, setInfo] = useState<ExitInfo>();
  const [busy, setBusy] = useState(false);
  const [, setTick] = useState(0);

  // The line the card is showing now, so a slower answer for the
  // previous line cannot overwrite this one's.
  const nodeRef = useRef(node);
  nodeRef.current = node;
  const load = useCallback(
    async (force: boolean) => {
      setBusy(true);
      try {
        const out = await api.exitInfo(node, force);
        if (nodeRef.current === node) setInfo(out);
      } catch {
        if (nodeRef.current === node) setInfo(undefined);
      } finally {
        if (nodeRef.current === node) setBusy(false);
      }
    },
    [node],
  );
  // Re-check when the line or the connection state changes; the old
  // answer belongs to the old exit, so it goes first.
  useEffect(() => {
    setInfo(undefined);
    load(false);
  }, [load, active, startedAt]);
  useEffect(() => {
    if (!startedAt) return;
    const id = setInterval(() => setTick((n) => n + 1), 1000);
    return () => clearInterval(id);
  }, [startedAt]);

  const ip = info?.ip;
  // The operator as people know it: "AS906 DMIT" reads as DMIT.
  const org = info?.org?.replace(/^AS\d+\s+/i, "").trim() || info?.org;
  const location = info?.country ? placeOf("", lang, info.country, info.city).place : undefined;
  const type = ["home", "mobile", "airport", "datacenter"].includes(info?.type ?? "") ? info!.type : "unknown";
  const quality = ["good", "mid", "bad"].includes(info?.quality ?? "") ? info!.quality : "unknown";
  const typeTone =
    type === "home" ? "bg-good/15 text-good" : type === "airport" ? "bg-accent/15 text-accent-ink" : "bg-fg/[0.06] text-muted";
  const qualityTone =
    quality === "good" ? "bg-good text-bg" : quality === "mid" ? "bg-warn text-bg" : quality === "bad" ? "bg-bad text-bg" : "bg-fg/[0.08] text-muted";
  const uptime = startedAt ? formatUptime(Date.now() - Date.parse(startedAt)) : "—";
  return (
    <section className="card flex flex-col p-6 transition-shadow has-[[data-line-card]:hover]:shadow-[0_0_0_1px_rgb(var(--accent2)/0.5)]" data-exit-card>
      <div className="dash-art">{action}</div>
      <div className="flex items-center justify-between text-[17px] font-semibold">
        <span className="flex items-center gap-2">
          <span className={`h-2.5 w-2.5 shrink-0 rounded-full ${active ? "bg-good" : "bg-fg/25"}`} aria-hidden />
          {t("home.lineExit")}
        </span>
        <button className="flex items-center text-[13px] font-normal text-accent2 hover:underline" onClick={() => goTo("locations")} data-line-card>
          {t("home.change")} <ChevronRight size={14} />
        </button>
      </div>
      <div className="exit-line mt-3 inline-flex max-w-full self-start rounded-full bg-fg/[0.06] px-3.5 py-1.5 text-[14px] font-medium">
        <span className="truncate">
          {!status?.running ? t("home.notConnected") : node ? label : t("home.exitDirect")}
          {node && ms ? ` · ${ms} ms` : ""}
        </span>
      </div>
      {sub && node ? <div className="mt-1.5 truncate text-[12.5px] text-muted">{sub}</div> : null}
      {pickLine && (
        <button className="mt-1 self-start text-[13px] font-medium text-accent2 hover:underline" onClick={() => goTo("locations")}>
          {pickLine}
        </button>
      )}
      <div className="mt-4 flex items-center gap-3.5" data-exit-ip>
        <span className="flex h-11 w-11 shrink-0 items-center justify-center overflow-hidden rounded-full bg-fg/[0.04] ring-1 ring-line" aria-hidden>
          {info?.country && !hidden ? <Flag code={info.country} size={60} /> : <Globe2 size={20} className="text-muted" />}
        </span>
        <div className="min-w-0 flex-1">
          <div className={`truncate text-[26px] font-semibold leading-tight tracking-tight ${ip ? "tabular-nums" : "text-[20px] text-muted"}`} data-exit-ip-value>
            {ip ? (hidden ? maskIP(ip) : ip) : t("home.exitIPUnknown")}
          </div>
          <div className="mt-1 flex flex-wrap items-center gap-1.5">
            <span className={`rounded-full px-2.5 py-0.5 text-[12.5px] font-medium ${typeTone}`} data-exit-type={type}>
              {t(`home.exitType.${type}` as "home.exitType.unknown")}
            </span>
            <span className={`rounded-full px-2.5 py-0.5 text-[12.5px] font-semibold ${qualityTone}`} data-exit-quality={quality}>
              {t(`home.exitQuality.${quality}` as "home.exitQuality.unknown")}
            </span>
            {location && !hidden && <span className="truncate text-[12.5px] text-muted">{pv.name(location)}</span>}
          </div>
        </div>
      </div>
      <div className="mt-auto flex flex-wrap items-center gap-1.5 pt-3 text-[12.5px] text-muted">
        <span className="min-w-0 truncate" title={org && !hidden ? org : undefined}>
          {t("home.exitOrg")} {org ? (hidden ? "••••" : org) : t("home.exitType.unknown")}
        </span>
        <span aria-hidden>·</span>
        <span className="shrink-0 tabular-nums">
          {t("home.uptime")} {uptime}
        </span>
        <span aria-hidden>·</span>
        <button className="flex shrink-0 items-center gap-1 font-medium text-accent2 hover:underline disabled:opacity-50 disabled:no-underline" onClick={() => load(true)} disabled={busy} data-exit-retry>
          <RefreshCw size={11} className={busy ? "animate-spin" : ""} />
          {t("home.exitRetry")}
        </button>
      </div>
    </section>
  );
}

// MemoryCard: how much memory OmniLink holds, split between the app and
// an external core process (GET /v1/memory, polled while the page is
// visible). A built-in core runs inside the app, so its row just says so
// and the total is the app's alone.
function MemoryCard() {
  const { t } = useT();
  const mem = usePoll(api.memory, 5000).data;
  const mb = (n?: number) => (n === undefined ? "—" : (n / 1048576).toFixed(1));
  const app = mem?.app_bytes;
  const core = mem && !mem.core_builtin ? mem.core_bytes : undefined;
  const total = app === undefined ? undefined : app + (core ?? 0);
  const appPct = total ? (app! / total) * 100 : 0;
  return (
    <section className="card flex flex-col p-6" data-memory-card>
      <div className="flex items-center justify-between text-[17px] font-semibold">
        <span className="flex items-center gap-2">
          <MemoryStick size={16} />
          {t("home.memory")}
        </span>
        <button className="flex items-center text-muted transition-colors hover:text-fg" onClick={() => goTo("settings")} title={t("home.memoryOpen")} aria-label={t("home.memoryOpen")}>
          <ChevronRight size={16} />
        </button>
      </div>
      <div className="mt-3 flex items-baseline gap-1.5">
        <span className="text-[32px] font-semibold leading-none tabular-nums tracking-tight">{mb(total)}</span>
        <span className="text-[14px] font-medium text-muted">MB</span>
      </div>
      <div className="mt-4 flex h-2 overflow-hidden rounded-full bg-accent/15" aria-hidden>
        {total !== undefined && total > 0 && (
          <>
            <span className="bg-accent" style={{ width: `${appPct}%` }} />
            {(core ?? 0) > 0 && <span className="bg-accent/40" style={{ width: `${100 - appPct}%` }} />}
          </>
        )}
      </div>
      <div className="mt-4 space-y-2 text-[14px]">
        <div className="flex items-center gap-2">
          <span className="h-2.5 w-2.5 shrink-0 rounded-full bg-accent" aria-hidden />
          <span className="text-muted">{t("home.memoryApp")}</span>
          <span className="tabular-nums">{app === undefined ? "—" : `${mb(app)} MB`}</span>
        </div>
        <div className="flex items-center gap-2">
          <span className="h-2.5 w-2.5 shrink-0 rounded-full bg-accent/40" aria-hidden />
          <span className="text-muted">
            {t("home.memoryCore")}
            {mem && !mem.core_builtin && mem.core_name ? ` · ${mem.core_name}` : ""}
          </span>
          <span className="tabular-nums">{!mem || core === undefined ? (mem?.core_builtin ? t("home.memoryBuiltin") : "—") : `${mb(core)} MB`}</span>
        </div>
      </div>
    </section>
  );
}

// LanCard: this computer's address on the local network and whether
// other devices may use its proxy (GET /v1/lan; the switch writes the
// same allow_lan setting as Settings). The split-traffic stats sit
// underneath, filling the card beside the taller site-test card.
function LanCard({ on }: { on: boolean }) {
  const pv = usePrivacy();
  const { t } = useT();
  const toast = useToast();
  const { refresh } = useApp();
  const lanPoll = usePoll(api.lan, 10000);
  const lan = lanPoll.data;
  const [busy, setBusy] = useState(false);
  const ipv4 = lan?.addresses.find((a) => /^\d{1,3}(?:\.\d{1,3}){3}$/.test(a.ip))?.ip;
  const allow = !!lan?.allow_lan;
  const toggle = async (v: boolean) => {
    setBusy(true);
    try {
      await api.patchSettings({ allow_lan: v });
      lanPoll.reload();
      refresh();
    } catch (e) {
      toast.fail(e);
      lanPoll.reload();
    } finally {
      setBusy(false);
    }
  };
  return (
    <section className="card flex flex-col p-6" data-lan-card>
      <div className="text-[13px] text-muted">{t("home.lanIP")}</div>
      <div className="mt-1 truncate text-[30px] font-semibold leading-tight tabular-nums tracking-tight" data-lan-ip>
        {ipv4 ? pv.ip(ipv4) : "—"}
      </div>
      <div className="mt-4 flex items-center justify-between gap-3 rounded-2xl bg-fg/[0.04] px-4 py-3.5">
        <div className="min-w-0">
          <div className="text-[15px] font-semibold">{t("home.lanProxy")}</div>
          <div className="mt-0.5 text-[12.5px] leading-snug text-muted">
            {!lan ? (
              "—"
            ) : allow ? (
              <>
                <span className="font-mono tabular-nums text-fg">{ipv4 && lan ? `${pv.ip(ipv4)}:${lan.port}` : lan ? pv.text(lan.listen) : "—"}</span>
                <span className="block">{t("home.lanOnHint")}</span>
              </>
            ) : (
              t("home.lanOff")
            )}
          </div>
        </div>
        <Switch label={t("home.lanProxy")} on={allow} disabled={!lan || busy} onChange={toggle} />
      </div>
      <SplitStats on={on} />
    </section>
  );
}

// CoreInfo: the running core at a glance, Clash-style: which core and
// version, where the system proxy points, the mixed port, how long the
// core has been up and how many rules are in force. Every value comes
// from GET /v1/status; uptime ticks once a second from started_at.
function CoreInfo() {
  const settings = usePoll(api.settings, 30000).data;
  const pv = usePrivacy();
  const { status } = useApp();
  const { t } = useT();
  const [, setTick] = useState(0);
  const startedAt = status?.running ? status.started_at : undefined;
  useEffect(() => {
    if (!startedAt) return;
    const id = setInterval(() => setTick((n) => n + 1), 1000);
    return () => clearInterval(id);
  }, [startedAt]);
  if (!status) return null;
  const coreName = status.core === "mihomo" ? "Mihomo" : status.core === "xray" ? "Xray" : status.core === "concord" ? "Concord" : status.core;
  const version = status.core_version && status.core_version !== "unknown" ? `${status.core_version.startsWith("v") ? "" : "v"}${status.core_version} ${coreName}` : coreName;
  const listen = status.listen || "";
  const port = listen.split(":").pop() ?? "";
  const sysAddr = proxyAddresses(status).active;
  const uptime = startedAt ? formatUptime(Date.now() - Date.parse(startedAt)) : "—";
  const rows: [string, string][] = [
    [t("home.coreVersion"), version],
    [t("home.sysProxyAddr"), sysAddr ? pv.text(sysAddr) : "—"],
    [t("home.mixedPort"), port || "—"],
    ...(settings?.http_listen ? [[settings.http_listen === "127.0.0.1:7897" ? "Codex" : t("set.http"), settings.http_listen.split(":").pop() || "—"] as [string, string]] : []),
    [t("home.uptime"), uptime],
    [t("home.rulesCount"), status.rules !== undefined ? String(status.rules) : "—"],
  ];
  return (
    <section className="card flex flex-col p-6" data-core-info>
      <div className="flex items-center gap-2 text-[17px] font-semibold"><Cpu size={16} />{t("home.coreInfo")}</div>
      <div className="mt-3 text-[14px] text-muted">
        {rows.map(([name, value]) => (
          <div key={name} className="flex items-baseline justify-between gap-2 py-0.5">
            <span className="truncate">{name}</span>
            <span className="max-w-[65%] truncate tabular-nums text-fg" title={value}>{value}</span>
          </div>
        ))}
      </div>
    </section>
  );
}

// SiteTest: FlClash-style website latency card. Each site is opened for
// real through OmniLink's local proxy (POST /v1/check), so the time is
// measured and the via-line / direct label comes from the rules that
// actually decided it. The site list is editable and kept on this device.
interface SiteItem {
  name: string;
  host: string;
}

const defaultSites: SiteItem[] = [
  { name: "Google", host: "google.com" },
  { name: "YouTube", host: "youtube.com" },
  { name: "GitHub", host: "github.com" },
  { name: "ChatGPT", host: "chatgpt.com" },
  { name: "百度", host: "baidu.com" },
];

const sitesKey = "linker.siteTestSites";

// The address actually opened: a bare domain gets https, and Google gets
// its lightweight generate_204 endpoint instead of the search page.
function siteURL(host: string) {
  if (host === "google.com" || host === "www.google.com") return "https://www.google.com/generate_204";
  return `https://${host}/`;
}

// cleanHost accepts "bilibili.com", "https://www.bilibili.com/video" or a
// pasted URL and keeps just the host.
export function cleanHost(raw: string) {
  let s = raw.trim().toLowerCase();
  s = s.replace(/^[a-z][a-z0-9+.-]*:\/\//, "");
  s = s.split(/[/?#]/)[0];
  s = s.replace(/:\d+$/, "");
  return s;
}

function storedSites(): SiteItem[] {
  try {
    const raw = JSON.parse(localStorage.getItem(sitesKey) ?? "null") as SiteItem[] | null;
    if (Array.isArray(raw)) {
      const clean = raw
        .filter((x) => x && typeof x.name === "string" && typeof x.host === "string")
        .map((x) => ({ name: x.name.trim(), host: cleanHost(x.host) }))
        .filter((x) => x.name && x.host.includes("."))
        .slice(0, 12);
      if (clean.length) return clean;
    }
  } catch {
    /* fall through to the defaults */
  }
  return defaultSites;
}

// Brand tiles for the well-known sites; anything else gets its first
// letter on a neutral tile.
function siteTile(site: SiteItem) {
  const host = site.host.replace(/^www\./, "");
  if (host === "google.com") return { bg: "#2f6fed", label: "G" };
  if (host === "youtube.com") return { bg: "#e62117", label: "" };
  if (host === "github.com") return { bg: "#1b1f23", label: "GH" };
  if (host === "chatgpt.com" || host === "openai.com") return { bg: "#0e8a6d", label: "AI" };
  if (host === "baidu.com") return { bg: "#2440c9", label: "百" };
  if (host === "bilibili.com") return { bg: "#fb7299", label: "B" };
  return { bg: "rgb(var(--accent2))", label: site.name.slice(0, 1).toUpperCase() };
}

function SiteTest({ on, mode }: { on: boolean; mode: string }) {
  const pv = usePrivacy();
  const { t } = useT();
  const toast = useToast();
  const [sites, setSites] = useState<SiteItem[]>(storedSites);
  const [results, setResults] = useState<Record<string, SiteResult>>({});
  const [busy, setBusy] = useState(false);
  const [editing, setEditing] = useState(false);
  const [draft, setDraft] = useState<SiteItem[]>([]);

  const run = useCallback(
    async (list: SiteItem[]) => {
      if (!list.length) return;
      setBusy(true);
      try {
        const out = await api.checkSites(list.map((x) => ({ id: x.host, name: x.name, url: siteURL(x.host) })));
        const byHost: Record<string, SiteResult> = {};
        for (const r of out) byHost[r.id] = r;
        setResults(byHost);
      } catch (e) {
        toast.fail(e);
      } finally {
        setBusy(false);
      }
    },
    [toast],
  );

  // Test on arrival, and again when the connection or outbound mode
  // changes, since both change which way a site goes.
  useEffect(() => {
    if (on) run(sites);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [on, mode]);

  const openEdit = () => {
    setDraft(sites.map((x) => ({ ...x })));
    setEditing(true);
  };
  const save = () => {
    const clean = draft
      .map((x) => ({ name: x.name.trim(), host: cleanHost(x.host) }))
      .filter((x) => x.name && x.host.includes("."))
      .slice(0, 12);
    if (!clean.length) return;
    setSites(clean);
    try {
      localStorage.setItem(sitesKey, JSON.stringify(clean));
    } catch {
      /* the list lasts until the page closes */
    }
    setEditing(false);
    setResults({});
    if (on) run(clean);
  };

  return (
    <section className="card flex flex-col p-6" data-site-test>
      <div className="flex items-center justify-between gap-2">
        <span className="flex items-center gap-2 text-[17px] font-semibold">
          <Zap size={16} className="text-warn" />
          {t("home.site.title")}
        </span>
        <span className="flex items-center gap-2">
          <button
            className="flex items-center gap-1 text-[13px] text-accent2 hover:underline disabled:opacity-50 disabled:no-underline"
            onClick={() => run(sites)}
            disabled={!on || busy}
            title={t("home.site.again")} aria-label={t("home.site.again")} data-site-retest
          >
            <RefreshCw size={12} className={busy ? "animate-spin" : ""} />
            <span>{t("home.site.again")}</span>
          </button>
          <button
            className="flex items-center gap-1 rounded-full border border-line px-2.5 py-1 text-[13px] font-medium transition-colors hover:bg-fg/[0.05]"
            onClick={openEdit}
            title={t("home.site.edit")} aria-label={t("home.site.edit")} data-site-edit
          >
            <Pencil size={12} />
            <span>{t("home.site.edit")}</span>
          </button>
        </span>
      </div>
      <div className="mt-2 max-h-[145px] flex-1 overflow-y-auto">
        {sites.length === 0 && <p className="pt-2 text-[13px] text-muted">{t("home.site.empty")}</p>}
        {sites.map((site, i) => {
          const r = results[site.host];
          const tile = pv.privacy ? { bg: "rgb(var(--fg) / 0.18)", label: "•" } : siteTile(site);
          const via = r?.via;
          const msTone = !r || r.error || !r.ms ? "text-bad" : r.ms < 150 ? "text-good" : r.ms < 300 ? "text-warn" : "text-bad";
          return (
            <div key={site.host + i} className={`flex items-center gap-3 py-2 ${i > 0 ? "border-t border-line/60" : ""}`} data-site-row={site.host}>
              <span
                className="flex h-9 w-9 shrink-0 items-center justify-center rounded-[10px] text-[13px] font-bold text-white"
                style={{ background: tile.bg }}
                aria-hidden
              >
                {tile.label || <Play size={15} fill="currentColor" />}
              </span>
              <span className="min-w-0 flex-1">
                <span className="flex items-center gap-1.5">
                  <span className="truncate text-[15px] font-semibold">{pv.name(site.name)}</span>
                  {on && via && (
                    <span
                      className={`shrink-0 rounded px-1.5 py-px text-[11px] font-medium ${
                        via === "DIRECT" ? "bg-good/15 text-good" : via === "REJECT" ? "bg-bad/15 text-bad" : "bg-accent2/15 text-accent2"
                      }`}
                    >
                      {via === "DIRECT" ? t("home.site.viaDirect") : via === "REJECT" ? t("home.site.viaReject") : t("home.site.viaProxy")}
                    </span>
                  )}
                </span>
                <span className="block truncate text-[12.5px] text-muted">{pv.host(site.host)}</span>
              </span>
              <span className={`shrink-0 font-mono text-[15px] font-semibold tabular-nums ${r ? msTone : "text-muted"}`}>
                {!on ? (
                  <span className="text-[12.5px] font-normal text-muted">{t("home.site.off")}</span>
                ) : busy && !r ? (
                  <Loader2 size={15} className="animate-spin text-muted" />
                ) : r?.error || (r && !r.ms) ? (
                  t("home.site.fail")
                ) : r?.ms ? (
                  `${r.ms} ms`
                ) : (
                  "—"
                )}
              </span>
            </div>
          );
        })}
      </div>
      {editing && (
        <Modal
          title={t("home.site.editTitle")}
          onClose={() => setEditing(false)}
          footer={
            <>
              <button className="btn-ghost h-9 px-4 text-[14px]" onClick={() => setEditing(false)}>
                {t("home.site.cancel")}
              </button>
              <button className="btn-primary h-9 px-4 text-[14px] font-semibold" onClick={save} data-site-save>
                {t("home.site.save")}
              </button>
            </>
          }
        >
          <p className="text-[13.5px] text-muted">{t("home.site.editBody")}</p>
          <div className="mt-4 grid grid-cols-[1fr_1fr_36px] gap-2 text-[12.5px] text-muted">
            <span>{t("home.site.name")}</span>
            <span>{t("home.site.domain")}</span>
            <span />
          </div>
          <div className="mt-1.5 space-y-2">
            {draft.map((x, i) => (
              <div key={i} className="grid grid-cols-[1fr_1fr_36px] items-center gap-2">
                <input
                  type={pv.privacy ? "password" : "text"}
                  className="field w-full text-[14px]"
                  placeholder={t("home.site.namePh")}
                  value={x.name}
                  onChange={(e) => setDraft(draft.map((y, j) => (j === i ? { ...y, name: e.target.value } : y)))}
                />
                <input
                  type={pv.privacy ? "password" : "text"}
                  className="field w-full font-mono text-[13px]"
                  placeholder={t("home.site.domainPh")}
                  value={x.host}
                  onChange={(e) => setDraft(draft.map((y, j) => (j === i ? { ...y, host: e.target.value } : y)))}
                />
                <button
                  className="flex h-9 w-9 items-center justify-center rounded-[10px] bg-bad/10 text-bad transition-colors hover:bg-bad/20"
                  aria-label={t("home.site.remove", { name: pv.name(x.name || x.host) })}
                  onClick={() => setDraft(draft.filter((_, j) => j !== i))}
                >
                  <Trash2 size={15} />
                </button>
              </div>
            ))}
          </div>
          <button
            className="mt-3 flex w-full items-center justify-center gap-1.5 rounded-xl border border-dashed border-line py-2.5 text-[14px] font-medium transition-colors hover:bg-fg/[0.04] disabled:opacity-50"
            disabled={draft.length >= 12}
            onClick={() => setDraft([...draft, { name: "", host: "" }])}
            data-site-add
          >
            <Plus size={15} />
            {t("home.site.add")}
          </button>
          <p className="mt-3 rounded-xl bg-fg/[0.04] px-3.5 py-2.5 text-[12.5px] leading-snug text-muted">{t("home.site.note")}</p>
        </Modal>
      )}
    </section>
  );
}

// formatUptime renders a duration as HH:MM:SS, with days when it runs
// past a day ("2d 03:04:05").
export function formatUptime(ms: number) {
  const total = Math.max(0, Math.floor(ms / 1000));
  const days = Math.floor(total / 86400);
  const h = Math.floor((total % 86400) / 3600);
  const m = Math.floor((total % 3600) / 60);
  const sec = total % 60;
  const pad = (n: number) => String(n).padStart(2, "0");
  return `${days > 0 ? `${days}d ` : ""}${pad(h)}:${pad(m)}:${pad(sec)}`;
}
