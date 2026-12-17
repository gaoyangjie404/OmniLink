import { useCallback, useEffect, useState } from "react";
import { PlanBar, urgent } from "../components/SubPlan";
import { ArrowDown, ArrowUp, Check, ChevronRight, ClipboardPaste, Eye, EyeOff, FileCode2, Loader2, Power, RefreshCw, Rss, Stethoscope } from "lucide-react";
import { api, type Diagnosis, type Probe, type Region } from "../api";
import { goTo, useApp, useTraffic } from "../state";
import { useT } from "../i18n";
import { bytes, speed } from "../format";
import { placeOf, qualityOf } from "../region";
import { autoMember, currentNode, mainGroup } from "../simple";
import { Segmented, Switch, usePoll, useToast } from "../components/ui";
import { reasonText } from "../errors";
import { ElevateBanner, EnhancedSwitch, HelperStaleBanner, needsManualHelper } from "../components/Enhanced";
import { Spark } from "../components/Spark";
import { Flag } from "../components/Flag";
import { AddSubscriptionDialog, ImportDialog } from "../components/dialogs";
import { MigrationDialog } from "../components/MigrationDialog";
import { Onboarding } from "../components/Onboarding";
import { setGuideState, showGuide } from "../onboarding";
import { AppIcon } from "../components/AppIcon";

export default function Home() {
  const { status, refresh, delays, regions } = useApp();
  const traffic = useTraffic();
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
      toast.ok(t("home.movedPort", { addr: freeListen }));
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
        toast.ok(proxied ? t("home.onToast") : t("ov.startedNoProxy", { addr: status.listen }));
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
        <p className="mt-2 max-w-md text-[14px] leading-relaxed text-muted">{t("home.welcomeBody")}</p>
        <div className="mt-8 flex gap-3">
          <button className="btn-primary h-10 px-5 text-[14px]" onClick={() => setDialog("import")}>
            <ClipboardPaste size={15} /> {t("home.pasteLink")}
          </button>
          <button className="btn-ghost h-10 px-5 text-[14px]" onClick={() => setDialog("sub")}>
            <Rss size={15} /> {t("home.addSub")}
          </button>
        </div>
        <button className="mt-3 inline-flex items-center gap-1.5 text-[13px] text-accent2 hover:underline" onClick={() => setDialog("import")}>
          <FileCode2 size={14} /> {t("home.importClash")}
        </button>
        <p className="mt-6 text-[12px] text-muted">{t("home.welcomeHint")}</p>
        <button className="mt-4 text-[13px] text-accent2 hover:underline" onClick={() => setDialog("migration")}>{t("migration.entry")}</button>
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

  return (
    <div className="page-scroll flex min-h-0 flex-1 flex-col overflow-y-auto">
      <div className="drag h-8 shrink-0" />
      <div className="mx-auto flex w-full max-w-[1600px] flex-col gap-3.5 px-8 pb-6">
        <HelperStaleBanner />
        {/* Connection and live traffic */}
        <section className="card shrink-0 px-6 pb-4 pt-6">
          <div className="flex items-center gap-5">
            <div className="min-w-0 flex-1">
              <h1 className="flex items-center gap-3 text-[26px] font-semibold tracking-tight">
                <span className="relative flex h-2.5 w-2.5 shrink-0" aria-hidden>
                  {active && <span className="absolute inset-0 animate-ping rounded-full bg-good/40" />}
                  <span className={`relative h-2.5 w-2.5 rounded-full ${active ? "bg-good" : paused ? "bg-warn" : "bg-fg/25"}`} />
                </span>
                {paused ? t("home.paused") : on ? t("home.connected") : t("home.notConnected")}
                {!on ? (
                  <button className="btn-primary h-11 px-6 text-[14px] font-semibold tracking-normal shadow-card" onClick={toggle} disabled={busy}>
                    {busy ? <Loader2 size={16} className="animate-spin" /> : <Power size={16} />} {t("home.turnOn")}
                  </button>
                ) : (
                  <button className="btn-ghost h-11 px-6 text-[14px] font-semibold tracking-normal" onClick={stop} disabled={busy} data-home-stop>
                    {busy ? <Loader2 size={16} className="animate-spin" /> : <Power size={16} />} {t("home.stop")}
                  </button>
                )}
              </h1>
              <p className="mt-0.5 flex items-center gap-1.5 text-[13px] text-muted">
                {active && place && <Flag code={place.code} size={15} />}
                <span className="truncate">
                  {paused
                    ? t("home.pausedBodyMode")
                    : on
                    ? direct
                      ? t("home.usingDirect")
                      : place
                      ? t("home.using", { place: isAuto ? t("home.autoPlace", { place: place.place }) : place.place })
                      : t("home.usingUnknown")
                    : startError
                    ? ""
                    : t("home.tapToConnect")}
                </span>
                {active && !direct && <span className={`shrink-0 rounded-full bg-fg/[0.05] px-2.5 py-0.5 text-[12px] font-semibold ${qualityTone}`}>{qualityText}{d?.ms ? ` · ${d.ms} ms` : ""}</span>}
                {active && (direct || q === "down") && (
                  <button className="shrink-0 font-medium text-accent2 hover:underline" onClick={() => goTo("locations")}>
                    · {t(direct ? "home.pickLine" : "home.switchLine")}
                  </button>
                )}
                {!on && startError && (
                  <span className="min-w-0 text-bad" title={startError.raw}>
                    {startError.text}
                    {startError.hint && !freeListen && <span className="ml-1 text-muted">{startError.hint}</span>}
                  </span>
                )}
                {!on && issue?.reason === "port_in_use" && issue.holder_pid ? (
                  <span className="shrink-0 text-muted" data-port-holder>
                    ·{" "}
                    {issue.holder_linker
                      ? t("home.portHolderLinker", { pid: issue.holder_pid })
                      : t("home.portHolder", { name: issue.holder_name || "?", pid: issue.holder_pid })}
                  </span>
                ) : null}
                {!on && freeListen && (
                  <button className="btn-ghost ml-1 h-7 shrink-0 px-2.5 text-[12px]" disabled={busy} onClick={useFreePort}>
                    {t("home.useFreePort", { port: freeListen.split(":").pop() ?? freeListen })}
                  </button>
                )}
              </p>
            </div>
          </div>
          <div className="mt-5 flex flex-wrap items-center gap-x-6 gap-y-3 border-t border-line/70 pt-4">
            <div className="min-w-[280px] flex-1">
              <Segmented compact value={mode.value} options={modes} onChange={setMode} />
              <p className="mt-1.5 text-[11.5px] leading-snug text-muted">{mode.body}</p>
              {status.network_policy && (
                <button className="mt-1 text-left text-[11.5px] leading-snug text-accent2 hover:underline" onClick={() => goTo("settings")}>
                  {t("home.byNetwork", { name: status.network_policy })}
                </button>
              )}
            </div>
            {!server && (
              <div className="flex items-center gap-3" title={t(xrayTUNUnavailable ? "set.core.xrayHint" : status.helper_setup ? "tun.hintManual" : "tun.hint")}>
                <div>
                  <div className="text-[12.5px] font-medium">{t("tun.title")}</div>
                  {xrayTUNUnavailable ? (
                    <div className="text-[11px] text-muted">{t("set.core.xrayHint")}</div>
                  ) : needsManualHelper(status) ? (
                    <button className="block max-w-full text-left text-[11px] leading-snug text-accent2 hover:underline" onClick={() => goTo("settings")}>
                      {t("tun.manualShort")}
                    </button>
                  ) : (
                    <div className="text-[11px] text-muted">{t("tun.short")}</div>
                  )}
                </div>
                {xrayTUNUnavailable ? <Switch label={t("tun.title")} on={false} disabled onChange={() => {}} /> : <EnhancedSwitch />}
              </div>
            )}
          </div>
          <div className="mt-3 flex items-start justify-between gap-3 text-[10.5px] text-muted">
            <StatusChips server={server} />
          </div>
        </section>

        {/* Current node and live traffic */}
        <div className="grid shrink-0 grid-cols-2 gap-3.5">
          <div className="card flex flex-col p-5 transition-shadow has-[[data-line-card]:hover]:shadow-[0_0_0_1px_rgb(var(--accent2)/0.5)]">
            <button onClick={() => goTo("locations")} className="flex flex-col text-left" data-line-card>
            <div className="flex items-center justify-between text-[12px] text-muted">
              {t("home.location")}
              <span className="flex items-center text-accent2">
                {t("home.change")} <ChevronRight size={14} />
              </span>
            </div>
            <div className="mt-2.5 flex items-center gap-3">
              <Flag code={place?.code} size={30} />
              <div className="min-w-0">
                <div className="truncate text-[15px] font-semibold">{direct ? t("home.noLine") : isAuto ? t("home.auto") : place?.place ?? "—"}</div>
                <div className="truncate text-[11.5px] text-muted">{direct ? t("home.noLineHint") : (node && status.nicknames?.[node]) || place?.label}</div>
              </div>
            </div>
          </button>
            {active && !direct && <ExitIP region={node ? regions[node] : undefined} />}
          </div>
          <section className="card flex flex-col p-5">
            <div className="flex items-center justify-between text-[12px] text-muted">
              {t("home.traffic")}
              <button className="flex items-center text-accent2 hover:underline" onClick={() => goTo("stats")}>
                {t("home.usage")} <ChevronRight size={14} />
              </button>
            </div>
            <div className="mt-2.5 flex gap-8">
              {[
                { icon: <ArrowUp size={12} />, label: t("ov.upload"), v: traffic?.up_bps, total: traffic?.up_total },
                { icon: <ArrowDown size={12} />, label: t("ov.download"), v: traffic?.down_bps, total: traffic?.down_total },
              ].map((x) => (
                <div key={x.label}>
                  <div className="flex items-center gap-1 text-[11px] text-muted">
                    {x.icon} {x.label}
                  </div>
                  <div className="font-mono text-[20px] font-semibold tabular-nums">{on && traffic ? speed(x.v ?? 0) : "—"}</div>
                  <div className="font-mono text-[10.5px] tabular-nums text-muted">{traffic ? bytes(x.total ?? 0) : ""}</div>
                </div>
              ))}
              {on && traffic ? <div className="ml-auto self-end text-[11.5px] text-muted">{t("home.conns", { n: traffic.connections })}</div> : null}
            </div>
            <div className="mt-2">
              <Spark history={on ? traffic?.history ?? [] : []} height={44} id="home-spark" />
            </div>
          </section>
        </div>
        {status.core !== "xray" && <ElevateBanner />}
        {/* Network check (left, same width as the line card) and core info */}
        <div className="grid shrink-0 grid-cols-2 gap-3.5">
          <NetCheck on={on} lineDown={active && !direct && q === "down"} />
          <CoreInfo />
        </div>

        <Stats />

        {/* Fills the rest of the window; each list scrolls on its own. */}
        <div className="grid h-[320px] shrink-0 grid-cols-2 gap-3.5">
          <Fastest />
          <OnlineApps />
        </div>
      </div>
    </div>
  );
}

// Fastest: the quickest lines right now. Clicking a line switches the
// main group to it, same as choosing it on the Locations page.
function Fastest() {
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
      toast.ok(t("loc.switched", { place: placeOf(m, lang, regions[m]?.country, regions[m]?.city).place }));
    } catch (e) {
      toast.fail(e);
    } finally {
      setSwitching(undefined);
    }
  };
  return (
    <section className="card flex min-h-0 flex-col p-4">
      <div className="flex items-center justify-between text-[12px] text-muted">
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
        {lines.length === 0 && <p className="pt-2 text-[12px] text-muted">{t("home.fastestEmpty")}</p>}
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
              title={active ? t("loc.current") : t("home.fastestSwitch", { place: p.place })}
              data-fastest-line={m}
              className={`flex h-[42px] w-full items-center gap-3 rounded-xl px-2.5 text-left transition-colors ${
                active ? "bg-accent/[0.12] font-semibold" : "hover:bg-fg/[0.05]"
              } ${switching && !busy ? "opacity-60" : ""}`}
            >
              <Flag code={p.code} size={18} />
              <span className="min-w-0 flex-1 truncate text-[13px]">{status?.nicknames?.[m] || p.label}</span>
              {active && <Check size={14} className="shrink-0 text-accent2" aria-label={t("loc.current")} />}
              {busy && <Loader2 size={14} className="shrink-0 animate-spin text-accent2" />}
              <span className="shrink-0 text-[11.5px] text-muted">{p.place}</span>
              <span className={`w-16 shrink-0 text-right font-mono text-[12px] font-semibold tabular-nums ${(delays[m]?.ms ?? 999) < 150 ? "text-good" : (delays[m]?.ms ?? 999) < 300 ? "text-warn" : "text-bad"}`}>{delays[m]?.ms} ms</span>
            </button>
          );
        })}
      </div>
    </section>
  );
}

// OnlineApps: apps using the network now and where they go.
function OnlineApps() {
  const { regions } = useApp();
  const { t, lang } = useT();
  const apps = (usePoll(api.apps, 5000).data?.apps ?? [])
    .filter((a) => !a.background)
    .sort((a, b) => Date.parse(b.last_seen) - Date.parse(a.last_seen));
  return (
    <section className="card flex min-h-0 flex-col p-4">
      <div className="flex items-center justify-between text-[12px] text-muted">
        {t("home.onlineApps")}
        <button className="flex items-center text-accent2 hover:underline" onClick={() => goTo("apps")}>
          {t("home.all")} <ChevronRight size={14} />
        </button>
      </div>
      <div className="mt-2 min-h-0 flex-1 overflow-y-auto pr-1">
        {apps.length === 0 && <p className="pt-2 text-[12px] text-muted">{t("apps.emptyOn")}</p>}
        {apps.map((a) => {
          const p = a.via && a.via !== "DIRECT" ? placeOf(a.via, lang, regions[a.via]?.country, regions[a.via]?.city) : undefined;
          return (
            <div key={a.path} className="flex h-[42px] items-center gap-3 px-2">
              <AppIcon app={a} size={24} />
              <span className="min-w-0 flex-1 truncate text-[13px]">{a.name}</span>
              <span className="flex shrink-0 items-center gap-1.5 text-[11.5px] text-muted">
                {p ? <Flag code={p.code} size={14} /> : null}
                {p ? p.place : a.via ? t("apps.viaDirect") : ""}
              </span>
            </div>
          );
        })}
      </div>
    </section>
  );
}

// Stats: subscriptions, nodes, countries and apps at a glance.
function Stats() {
  const { status, regions } = useApp();
  const { t, lang } = useT();
  const subs = usePoll(api.subscriptions, 30000).data;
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
            <span className="truncate text-[12px] text-muted">{x.label}</span>
          </button>
        ))}
      </div>
      {plan?.usage && (
        <button onClick={() => goTo("subscriptions")} className="mt-3 block w-full rounded-lg px-1 text-left transition-colors hover:bg-fg/[0.03]" title={plan.name}>
          <div className="text-[12px] text-muted">{t("plan.of", { name: plan.name })}</div>
          <PlanBar usage={plan.usage} compact />
        </button>
      )}
      {countries.length > 0 && (
        <div className="mt-3 flex flex-wrap items-center gap-1.5 overflow-hidden" style={{ maxHeight: 30 }}>
          {shown.map(([code, n]) => (
            <button
              key={code}
              onClick={() => goTo("locations")}
              className="flex items-center gap-1.5 rounded-full bg-fg/[0.04] py-1 pl-2 pr-2.5 text-[12px] transition-colors hover:bg-fg/[0.07]"
            >
              <Flag code={code} size={14} />
              <span>{placeOf(code, lang, code).place}</span>
              <span className="tabular-nums text-muted">{n}</span>
            </button>
          ))}
          {countries.length > shown.length && <span className="px-1 text-[12px] text-muted">+{countries.length - shown.length}</span>}
          {dead > 0 && (
            <button className="px-1 text-[12px] text-muted hover:text-fg" onClick={() => goTo("locations")}>
              {t("home.stat.dead", { n: dead })}
            </button>
          )}
          {unknown > 0 && <span className="px-1 text-[12px] text-muted">{t("home.stat.unknown", { n: unknown })}</span>}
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
        {p && p.samples > 0 && !gone && p.avg_ms !== undefined && <div className="truncate text-[10.5px]">{t("net.detail", { j: p.jitter_ms ?? 0, lost: p.lost, n: p.samples })}</div>}
      </div>
    );
  };
  return (
    <section className="card flex flex-col p-4">
      <div className="flex items-center justify-between text-[12px] text-muted">
        <span className="flex items-center gap-1.5">
          <Stethoscope size={13} /> {t("net.title")}
        </span>
        <button className="flex items-center gap-1 text-accent2 hover:underline disabled:opacity-50" onClick={run} disabled={busy}>
          <RefreshCw size={11} className={busy ? "animate-spin" : ""} /> {t("net.again")}
        </button>
      </div>
      <div className="mt-2.5 flex items-center gap-2 text-[14px] font-semibold">
        <span className={`h-2 w-2 shrink-0 rounded-full ${dot}`} />
        <span className={`truncate ${tone}`}>{d ? t(`net.v.${verdict}` as "net.v.ok") : busy ? t("net.checking") : t("net.short")}</span>
      </div>
      {d ? (
        <div className="mt-1.5 space-y-0.5 text-[11.5px] text-muted">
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
        <p className="mt-1.5 text-[11.5px] leading-snug text-muted">{t("net.body")}</p>
      )}
    </section>
  );
}

// The exit IP shown masked: the same shape for every address, so a
// screenshot gives nothing away (not even the address's length).
export function maskIP(ip: string) {
  return ip.includes(":") ? "••••:••••:••••::••••" : "•••.•••.•••.•••";
}

const hideKey = "linker.hideExitIP";

function storedHidden() {
  try {
    return localStorage.getItem(hideKey) === "1";
  } catch {
    return false;
  }
}

// ExitIP: where the current line's traffic leaves the internet (its exit
// location check): the address, the network operator and the place, all
// from the measured exit region. The mask button hides all three for
// screenshots; the choice is kept on this device. Rows the check has not
// measured are left out rather than guessed.
function ExitIP({ region }: { region?: Region }) {
  const { t, lang } = useT();
  const [hidden, setHidden] = useState(storedHidden);
  const toggle = () => {
    const next = !hidden;
    setHidden(next);
    try {
      localStorage.setItem(hideKey, next ? "1" : "0");
    } catch {
      /* fine without it: the choice lasts until the page closes */
    }
  };
  const ip = region?.ip;
  const label = hidden ? t("home.exitIPShow") : t("home.exitIPHide");
  // The operator as people know it: "AS906 DMIT" reads as DMIT.
  const provider = region?.org?.replace(/^AS\d+\s+/i, "").trim() || region?.org;
  const location = region?.country ? placeOf("", lang, region.country, region.city).place : undefined;
  const row = (name: string, value?: string) =>
    value ? (
      <div className="flex items-center gap-2 text-[11.5px]">
        <span className="shrink-0 text-muted">{name}</span>
        <span className="min-w-0 flex-1 truncate">{hidden ? "••••" : value}</span>
      </div>
    ) : null;
  return (
    <div className="mt-2.5 space-y-1 border-t border-line/70 pt-2" data-exit-ip>
      <div className="flex items-center gap-2 text-[11.5px]">
        <span className="shrink-0 text-muted">{t("home.exitIP")}</span>
        <span className={`min-w-0 flex-1 truncate ${ip ? "font-mono tabular-nums" : "text-muted"}`} data-exit-ip-value>
          {ip ? (hidden ? maskIP(ip) : ip) : t("home.exitIPUnknown")}
        </span>
        {ip && (
          <button
            className="-my-1 flex h-6 w-6 shrink-0 items-center justify-center rounded-md text-muted transition-colors hover:bg-fg/[0.06] hover:text-fg"
            onClick={toggle}
            title={label}
            aria-label={label}
            aria-pressed={hidden}
            data-exit-ip-toggle
          >
            {hidden ? <EyeOff size={13} /> : <Eye size={13} />}
          </button>
        )}
      </div>
      {row(t("home.provider"), provider)}
      {row(t("home.exitLocation"), location)}
    </div>
  );
}

// CoreInfo: the running core at a glance, Clash-style: which core and
// version, where the system proxy points, the mixed port, how long the
// core has been up and how many rules are in force. Every value comes
// from GET /v1/status; uptime ticks once a second from started_at.
function CoreInfo() {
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
  const coreName = status.core === "mihomo" ? "Mihomo" : status.core === "xray" ? "Xray" : status.core;
  const version = status.core_version ? `${status.core_version.startsWith("v") ? "" : "v"}${status.core_version} ${coreName}` : coreName;
  // The address the system proxy points at; before it is set, the mixed
  // listen address as a local app would use it.
  const listen = status.listen || "";
  const port = listen.split(":").pop() ?? "";
  const sysAddr = status.system_proxy?.server || listen.replace(/^(0\.0\.0\.0|\[::\]|::):/, "127.0.0.1:");
  const uptime = startedAt ? formatUptime(Date.now() - Date.parse(startedAt)) : "—";
  const rows: [string, string][] = [
    [t("home.coreVersion"), version],
    [t("home.sysProxyAddr"), sysAddr || "—"],
    [t("home.mixedPort"), port || "—"],
    [t("home.uptime"), uptime],
    [t("home.rulesCount"), status.rules !== undefined ? String(status.rules) : "—"],
  ];
  return (
    <section className="card flex flex-col p-4" data-core-info>
      <div className="text-[12px] text-muted">{t("home.coreInfo")}</div>
      <div className="mt-1.5 text-[11.5px] text-muted">
        {rows.map(([name, value]) => (
          <div key={name} className="flex items-baseline justify-between gap-2 py-0.5">
            <span className="truncate">{name}</span>
            <span className="shrink-0 font-mono tabular-nums text-fg">{value}</span>
          </div>
        ))}
      </div>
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

// The host of a DNS server address (udp://1.1.1.1, https://dns.example/x,
// 8.8.8.8): enough to recognise it, without a path that may hold an ID.
export function dnsHost(addr: string) {
  const s = addr.trim();
  if (!s) return "";
  try {
    if (s.includes("://")) return new URL(s).hostname.replace(/^\[|\]$/g, "");
  } catch {
    /* not a URL: show it as written, up to a path */
  }
  return s.split("/")[0];
}

// StatusChips: the settings that change how traffic flows, at a glance.
// Each opens the row that changes it, which flashes.
function StatusChips({ server }: { server: boolean }) {
  const { status } = useApp();
  const { t } = useT();
  const settings = usePoll(api.settings, 30000).data;
  if (!status) return <div />;
  const on = (v: boolean) => (v ? t("home.st.on") : t("home.st.off"));
  const chips: { key: string; label: string; value: string; lit?: boolean; go: () => void }[] = [];
  const sp = status.system_proxy;
  if (!server && sp) chips.push({ key: "sysproxy", label: t("ov.sysproxy"), value: on(!!sp.enabled && status.running), lit: !!sp.enabled && status.running, go: () => goTo("overview", "sysproxy") });
  if (!server && (status.core !== "xray" || status.xray_tun_available)) chips.push({ key: "enhanced", label: t("tun.title"), value: on(!!status.tun), lit: !!status.tun, go: () => goTo("settings", "enhanced") });
  if (settings) {
    const dns = settings.dns_remote.map(dnsHost).filter(Boolean);
    chips.push({ key: "dns", label: t("home.st.dns"), value: dns.length ? dns[0] + (dns.length > 1 ? ` +${dns.length - 1}` : "") : t("home.st.dnsDefault"), go: () => goTo("settings", "dns") });
    chips.push({ key: "ipv6", label: t("set.ipv6"), value: on(settings.ipv6 !== false), lit: settings.ipv6 !== false, go: () => goTo("settings", "ipv6") });
    chips.push({ key: "lan", label: t("home.st.lan"), value: on(settings.allow_lan), lit: settings.allow_lan, go: () => goTo("settings", "lan") });
  }
  return (
    <div className="flex min-w-0 flex-wrap items-center gap-1.5" data-status-chips>
      {chips.map((c) => (
        <button
          key={c.key}
          onClick={c.go}
          title={t("home.st.open", { name: c.label })}
          className="flex max-w-[220px] items-center gap-1.5 rounded-full bg-fg/[0.04] px-2 py-0.5 transition-colors hover:bg-fg/[0.08] hover:text-fg"
          data-status-chip={c.key}
        >
          {c.lit !== undefined && <span className={`h-1.5 w-1.5 shrink-0 rounded-full ${c.lit ? "bg-good" : "bg-fg/25"}`} aria-hidden />}
          <span className="shrink-0">{c.label}</span>
          <span className="truncate font-medium text-fg">{c.value}</span>
        </button>
      ))}
    </div>
  );
}
