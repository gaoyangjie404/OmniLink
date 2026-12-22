import { useNotificationToasts } from "./notifications";
import { Suspense, lazy, useEffect, useRef, useState } from "react";
import {
  Activity,
  Archive,
  AppWindow,
  MonitorSmartphone,
  Bot,
  Ellipsis,
  Eye,
  EyeOff,
  Waypoints,
  X,
  FileCode2,
  Globe2,
  House,
  Layers,
  ListOrdered,
  Network,
  Radio,
  BarChart3,
  Rss,
  ScrollText,
  Signpost,
  Settings as Gear,
  Loader2,
  PanelLeft,
  Search,
} from "lucide-react";
import { goTo, useApp, useTraffic } from "./state";
import { usePrivacy } from "./privacy";
import { api } from "./api";
import { QuickLinkConfirm } from "./components/QuickLinkConfirm";
import { useT } from "./i18n";
import { PageBoundary } from "./components/PageBoundary";
import { LogoMark } from "./components/LogoMark";
import { ReleaseNotesDialog, UpdateNotice } from "./components/Update";
import { speed } from "./format";
import { handleDialogKeys, useToast } from "./components/ui";
import { syncAppTheme } from "./theme";
import Home from "./pages/Home";
import Locations from "./pages/Locations";
const Apps = lazy(() => import("./pages/Apps"));
const Sites = lazy(() => import("./pages/Sites"));
const Devices = lazy(() => import("./pages/Devices"));
const NetworkAudit = lazy(() => import("./pages/NetworkAudit"));
const Overview = lazy(() => import("./pages/Overview"));
const Trace = lazy(() => import("./pages/Trace"));
const Policies = lazy(() => import("./pages/Policies"));
const Requests = lazy(() => import("./pages/Requests"));
const Logs = lazy(() => import("./pages/Logs"));
const Stats = lazy(() => import("./pages/Stats"));
const Rules = lazy(() => import("./pages/Rules"));
const Subscriptions = lazy(() => import("./pages/Subscriptions"));
const Agents = lazy(() => import("./pages/Agents"));
const Profile = lazy(() => import("./pages/Profile"));
const Backups = lazy(() => import("./pages/Backups"));
import Settings from "./pages/Settings";

// Everyday pages first; what only experts and agents need sits in Advanced.
const main = [
  { id: "home", label: "nav.home", icon: House, el: Home },
  { id: "locations", label: "nav.locations", icon: Globe2, el: Locations },
  { id: "apps", label: "nav.apps", icon: AppWindow, el: Apps },
  { id: "devices", label: "nav.devices", icon: MonitorSmartphone, el: Devices },
  { id: "sites", label: "nav.sites", icon: Signpost, el: Sites },
  { id: "agents", label: "nav.ai", icon: Bot, el: Agents },
  { id: "settings", label: "nav.settings", icon: Gear, el: Settings },
] as const;
const advanced = [
  { id: "policies", label: "nav.policies", icon: Layers, el: Policies },
  { id: "requests", label: "nav.requests", icon: Radio, el: Requests },
  { id: "stats", label: "nav.stats", icon: BarChart3, el: Stats },
  { id: "rules", label: "nav.rules", icon: ListOrdered, el: Rules },
  { id: "subscriptions", label: "nav.subscriptions", icon: Rss, el: Subscriptions },
  { id: "logs", label: "nav.logs", icon: ScrollText, el: Logs },
  { id: "overview", label: "nav.diagnostics", icon: Activity, el: Overview },
  { id: "trace", label: "nav.trace", icon: Waypoints, el: Trace },
  { id: "backups", label: "backup.title", icon: Archive, el: Backups },
  { id: "profile", label: "nav.profile", icon: FileCode2, el: Profile },
  { id: "audit", label: "audit.title", icon: Network, el: NetworkAudit },
] as const;
const pages = [...main, ...advanced];


export type PageId = (typeof pages)[number]["id"];

// The floating dock: five entries, everything else grouped under More.
const dock = [
  { id: "home", label: "nav.home", icon: House },
  { id: "locations", label: "nav.nodes", icon: Globe2 },
  { id: "subscriptions", label: "nav.subscriptions", icon: Rss },
  { id: "settings", label: "nav.settings", icon: Gear },
] as const;
const moreGroups = [
  { label: "nav.groupRouting", ids: ["policies", "rules"] },
  { label: "nav.advanced", ids: ["apps", "devices", "sites", "agents"] },
  { label: "nav.groupMonitor", ids: ["requests", "stats", "logs", "overview", "trace", "audit"] },
  { label: "nav.groupConfig", ids: ["backups", "profile"] },
] as const;

function initialPage(): PageId {
  const h = location.hash.slice(1) as PageId;
  return pages.some((p) => p.id === h) ? h : "home";
}

export default function App() {
  const [page, setPage] = useState<PageId>(initialPage);
  const [showMore, setShowMore] = useState(false);
  const moreRef = useRef<HTMLDivElement>(null);
  // More panel: Esc closes, Tab stays inside, focus returns to the dock.
  useEffect(() => {
    if (!showMore) return;
    const before = document.activeElement as HTMLElement | null;
    moreRef.current?.querySelector<HTMLElement>("button:not(:disabled)")?.focus();
    return () => before?.focus?.();
  }, [showMore]);
  const [showCmd, setShowCmd] = useState(false);
  const [sidebar] = useState(() => localStorage.getItem("linker.sidebar") === "on");
  // Collapsed rail: icons only, no labels or status text (mockup
  // 2026-12-22). The title-bar button toggles it; the wide page list
  // (sidebar, above) only shows while the rail is expanded.
  const [collapsed, setCollapsed] = useState(() => localStorage.getItem("linker.railCollapsed") === "on");
  const toggleSidebar = () => setCollapsed((v) => { localStorage.setItem("linker.railCollapsed", v ? "off" : "on"); return !v; });
  useEffect(() => {
    const k = (e: KeyboardEvent) => {
      if (!(e.metaKey || e.ctrlKey) || e.altKey || e.key.toLowerCase() !== "k" || e.repeat || e.isComposing) return;
      if (document.querySelector('[aria-modal="true"]:not([data-command-palette])')) return;
      e.preventDefault();
      setShowCmd((v) => !v);
    };
    window.addEventListener("keydown", k);
    return () => window.removeEventListener("keydown", k);
  }, []);
  const { status, offline, runTest, refresh } = useApp();
  const privacy = usePrivacy();
  const { t, pref } = useT();
  useNotificationToasts();
  useEffect(() => {
    api.appInfo().then((v) => (v?.lang ? api.setAppLang(pref).catch(() => undefined) : undefined));
  }, [pref]);
  useEffect(() => {
    syncAppTheme();
  }, []);
  const offered = (id: PageId) => !(id === "audit" && status?.features && !status.features.network_audit);
  useEffect(() => {
    if (!offered(page)) setPage("home");
  }, [page, status?.features?.network_audit]); // eslint-disable-line react-hooks/exhaustive-deps
  useEffect(() => {
    history.replaceState(null, "", `#${page}`);
    const go = (e: Event) => {
      if ((e as CustomEvent<string>).detail === "whats-new") {
        setPage("settings");
        window.dispatchEvent(new CustomEvent("linker-whats-new"));
        return;
      }
      setShowMore(false);
      setPage((e as CustomEvent<PageId>).detail);
    };
    const key = (e: KeyboardEvent) => {
      if (!(e.metaKey || e.ctrlKey) || e.altKey || e.shiftKey) return;
      const i = Number(e.key) - 1;
      if (i >= 0 && i < dock.length) {
        e.preventDefault();
        setPage(dock[i].id);
      }
    };
    window.addEventListener("linker-go", go);
    window.addEventListener("keydown", key);
    return () => {
      window.removeEventListener("linker-go", go);
      window.removeEventListener("keydown", key);
    };
  }, [page]);
  const Page = pages.find((p) => p.id === page)!.el;
  const running = status?.running;
  const paused = running && status?.mode === "direct";
  // Connected means traffic goes through a line: running, not paused
  // (direct mode) and the background answering. This one signal colours
  // the sidebar-top mark, its status dot and its status text.
  const connected = !!running && !paused && !offline;
  const stateText = offline ? t("state.offline") : paused ? t("home.paused") : running ? t("home.connected") : t("home.notConnected");
  const mac = /Mac/.test(navigator.platform);
  const inMore = !dock.some((d) => d.id === page);

  const go = (id: PageId) => {
    setShowMore(false);
    setPage(id);
  };

  return (
    <div className="relative flex h-full flex-col overflow-hidden bg-bg">
      {/* Slim title bar: the sidebar collapse button at the top left, live
          speed and updates at the right; the drag area on macOS (below the
          traffic lights). No app icon or name here: the brand mark lives at
          the top of the sidebar rail, and the window's own title (taskbar,
          Alt+Tab) is set natively. */}
      <header className={`drag flex min-h-[46px] shrink-0 items-center gap-3 px-6 pb-1 ${mac ? "pt-12" : "pt-2.5"}`}>
        <button
          className="no-drag hidden h-8 w-8 shrink-0 items-center justify-center rounded-lg bg-fg/[0.05] text-fg/70 transition-colors hover:bg-fg/[0.09] hover:text-fg min-[1100px]:flex"
          onClick={toggleSidebar}
          aria-label={t(collapsed ? "cmd.expandSidebar" : "cmd.collapseSidebar")}
          title={t(collapsed ? "cmd.expandSidebar" : "cmd.collapseSidebar")}
          aria-pressed={collapsed}
        >
          <PanelLeft size={16} />
        </button>
        <div className="no-drag ml-auto flex items-center gap-4">
          {running && <LiveSpeed />}
          <div className="w-56 max-w-[40vw]">
            <UpdateNotice />
          </div>
        </div>
      </header>
      <div className="flex min-h-0 flex-1">
      {/* FlClash-style narrow icon rail: the five everyday entries,
          everything else under More. */}
      <nav className={`no-drag flex shrink-0 flex-col items-center gap-1.5 px-2 pb-4 pt-1.5 transition-[width] ${collapsed ? "w-[60px]" : "w-[76px]"}`} aria-label={t("nav.home")}>
        {/* Brand mark at the top of the rail, no name and no badge; the
            connection state sits under it (the one place it is shown).
            Clicking goes Home, from any page. The mark is grey-blue while
            disconnected and teal (#0d9488, brighter in dark mode) while
            connected, with the dot and text turning green to match. */}
        <button
          onClick={() => go("home")}
          aria-label={`${t("nav.home")} · ${stateText}`}
          title={t("nav.home")}
          data-brand-home
          className="mb-2.5 flex w-[72px] shrink-0 flex-col items-center gap-1.5 rounded-2xl py-1 transition-colors hover:bg-fg/[0.05]"
        >
          <Logo connected={connected} />
          {!collapsed && (<span className={`flex max-w-full items-center gap-1 text-[11px] leading-tight transition-colors ${connected ? "font-medium text-[rgb(var(--sub-active-text))]" : "text-muted"}`}>
            <span className={`h-1.5 w-1.5 shrink-0 rounded-full transition-colors ${offline ? "bg-bad" : paused ? "bg-warn" : connected ? "bg-[rgb(var(--sub-active))]" : "bg-muted/50"}`} />
            <span className="truncate">{stateText}</span>
          </span>)}
        </button>
        {dock.map((d) => {
          const Icon = d.icon;
          const active = d.id === page && !showMore;
          return (
            <button key={d.id} onClick={() => go(d.id)} aria-current={active ? "page" : undefined} title={t(d.label)}
              className={`flex ${collapsed ? "h-11 w-11" : "h-[54px] w-[60px]"} flex-col items-center justify-center gap-1 rounded-[18px] text-[11px] transition-colors ${active ? "bg-fg/[0.13] font-semibold text-fg" : "text-fg/60 hover:bg-fg/[0.06] hover:text-fg"}`}>
              <Icon size={20} strokeWidth={active ? 2.1 : 1.7} />
              {!collapsed && t(d.label)}
            </button>
          );
        })}
        <button onClick={() => setShowMore((v) => !v)} aria-expanded={showMore} title={t("nav.more")}
          className={`flex ${collapsed ? "h-11 w-11" : "h-[54px] w-[60px]"} flex-col items-center justify-center gap-1 rounded-[18px] text-[11px] transition-colors ${showMore || inMore ? "bg-fg/[0.13] font-semibold text-fg" : "text-fg/60 hover:bg-fg/[0.06] hover:text-fg"}`}>
          <Ellipsis size={20} strokeWidth={showMore || inMore ? 2.1 : 1.7} />
          {!collapsed && t("nav.more")}
        </button>
        {/* Privacy mode: one tap masks names, domains and IPs for
            screenshots (yellow while on, like the mockup). */}
        <button onClick={privacy.toggle} aria-pressed={privacy.privacy} data-privacy-toggle
          title={privacy.privacy ? t("privacy.on") : t("set.privacy")} aria-label={t("set.privacy")}
          className={`mt-auto flex ${collapsed ? "h-11 w-11" : "h-[54px] w-[60px]"} flex-col items-center justify-center gap-1 rounded-[18px] text-[11px] transition-colors ${privacy.privacy ? "bg-warn/20 font-semibold text-warn" : "text-fg/60 hover:bg-fg/[0.06] hover:text-fg"}`}>
          {privacy.privacy ? <EyeOff size={20} strokeWidth={2.1} /> : <Eye size={20} strokeWidth={1.7} />}
          {!collapsed && t("nav.privacy")}
        </button>
      </nav>
      {sidebar && !collapsed && (
        <aside className="no-drag hidden w-52 shrink-0 overflow-y-auto px-3 pb-4 pt-1 min-[1100px]:block" aria-label={t("nav.more")}>
          {pages.filter((p) => offered(p.id)).map((p) => {
            const Icon = p.icon; const active = p.id === page;
            return (
              <button key={p.id} onClick={() => go(p.id)} aria-current={active ? "page" : undefined}
                className={`flex h-10 w-full items-center gap-2.5 rounded-xl px-3 text-left text-[14px] transition-colors ${active ? "bg-accent/[0.16] font-semibold text-fg" : "text-fg/70 hover:bg-fg/[0.05] hover:text-fg"}`}>
                <Icon size={16} strokeWidth={active ? 2.1 : 1.7} className={active ? "text-accent2" : ""} />
                <span className="truncate">{t(p.label)}</span>
              </button>
            );
          })}
        </aside>
      )}
      <main className="flex min-h-0 min-w-0 flex-1 flex-col overflow-hidden pb-2">
        {privacy.privacy && (
          <div className="mx-auto mb-2 flex w-full max-w-[1600px] shrink-0 items-center gap-2.5 rounded-2xl bg-warn/15 px-4 py-2.5 text-[13px] text-warn" data-privacy-banner>
            <EyeOff size={15} className="shrink-0" />
            <span className="min-w-0 flex-1"><span className="font-semibold">{t("privacy.on")}</span> · {t("privacy.banner")}</span>
            <button className="shrink-0 rounded-full px-2.5 py-1 font-medium transition-colors hover:bg-warn/20" onClick={() => privacy.setPrivacy(false)}>
              {t("privacy.turnOff")}
            </button>
          </div>
        )}
        <div className="mx-auto flex w-full max-w-[1600px] min-h-0 flex-1 flex-col">
          <PageBoundary key={page} title={t("page.errorTitle")} body={t("page.errorBody")} retry={t("page.retry")}>
            {offline ? <Offline /> : (<Suspense fallback={<div className="flex flex-1 items-center justify-center text-muted"><Loader2 size={18} className="animate-spin" /></div>}><Page /></Suspense>)}
          </PageBoundary>
          {!offline && <QuickLinkConfirm />}
          {!offline && <ReleaseNotesDialog />}
        </div>
      </main>
      </div>

      {showMore && (
        <div className="fixed inset-0 z-30 bg-black/25" onMouseDown={() => setShowMore(false)}>
          <div
            ref={moreRef}
            aria-modal="true"
            className="glass absolute bottom-6 left-[92px] max-h-[76vh] w-[min(560px,calc(92vw-92px))] overflow-y-auto rounded-[28px] p-5"
            onMouseDown={(e) => e.stopPropagation()}
            onKeyDown={(e) => handleDialogKeys(e, () => setShowMore(false))}
            role="dialog"
            aria-label={t("nav.more")}
          >
            <div className="mb-2 flex items-center justify-between">
              <span className="text-[16px] font-semibold">{t("nav.more")}</span>
              <button className="btn-icon" onClick={() => setShowMore(false)} aria-label={t("nav.more")}>
                <X size={16} />
              </button>
            </div>
            {moreGroups.map((g) => (
              <div key={g.label} className="mt-3">
                <div className="px-2 pb-1.5 text-[12px] font-medium text-muted">{t(g.label)}</div>
                <div className="grid grid-cols-2 gap-1.5">
                  {g.ids.filter(offered).map((id) => {
                    const p = pages.find((x) => x.id === id)!;
                    const Icon = p.icon;
                    const active = id === page;
                    return (
                      <button
                        key={id}
                        onClick={() => go(id)}
                        aria-current={active ? "page" : undefined}
                        className={`flex h-11 items-center gap-2.5 rounded-2xl px-3.5 text-left text-[14.5px] transition-colors ${
                          active ? "bg-accent/[0.16] font-semibold text-fg" : "bg-fg/[0.04] text-fg/80 hover:bg-fg/[0.08] hover:text-fg"
                        }`}
                      >
                        <Icon size={16} strokeWidth={active ? 2.1 : 1.7} className={active ? "text-accent2" : ""} />
                        <span className="min-w-0 flex-1 truncate">{t(p.label)}</span>
                        {id === "requests" && running && <LiveConnectionCount />}
                      </button>
                    );
                  })}
                </div>
              </div>
            ))}
          </div>
        </div>
      )}


      {showCmd && (
        <CommandPalette
          pages={pages.filter((p) => offered(p.id)).map((p) => ({ id: p.id, label: t(p.label) }))}
          actions={[
            { id: "mode-rule", label: t("home.mode.smart"), run: () => api.setMode("rule").then(refresh) },
            { id: "mode-global", label: t("home.mode.all"), run: () => api.setMode("global").then(refresh) },
            { id: "mode-direct", label: t("home.mode.pause"), run: () => api.setMode("direct").then(refresh) },
            running
              ? { id: "stop", label: t("cmd.stop"), run: () => api.stop().then(refresh) }
              : { id: "start", label: t("cmd.start"), run: () => api.start(true).then(refresh) },
            ...(status?.system_proxy
              ? [{ id: "system-proxy", label: t("hotkey.system_proxy"), run: () => api.systemProxy(!status.system_proxy?.enabled).then(refresh) }]
              : []),
            ...(status?.core === "xray"
              ? status.xray_tun_available ? [{ id: "tun", label: t("tun.title"), run: () => goTo("settings", "enhanced") }] : []
              : status?.core === "concord" ? []
              : [{ id: "tun", label: t("hotkey.tun"), run: () => api.setTUN(!status?.tun).then(refresh) }]),
            { id: "privacy", label: t("set.privacy"), run: () => privacy.toggle() },
            { id: "retest", label: t("cmd.retest"), run: () => runTest([...new Set((status?.groups ?? []).flatMap((g) => g.members).filter((m) => m !== "DIRECT" && m !== "REJECT"))]) },
          ]}
          onPage={(id) => { setShowCmd(false); go(id as PageId); }}
          onClose={() => setShowCmd(false)}
        />
      )}

    </div>
  );
}


// Keep the app shell and current page out of the one-second traffic updates.
function LiveSpeed() {
  const traffic = useTraffic();
  if (!traffic) return null;
  return (
    <span className="hidden font-mono text-[12px] tabular-nums text-muted sm:block">
      ↓ {speed(traffic.down_bps)} · ↑ {speed(traffic.up_bps)}
    </span>
  );
}

function LiveConnectionCount() {
  const traffic = useTraffic();
  if (!traffic?.connections) return null;
  return <span className="rounded-full bg-fg/[0.07] px-1.5 text-[11px] tabular-nums text-muted">{traffic.connections}</span>;
}

// Command palette (Cmd/Ctrl+K): search every page and common actions.
function CommandPalette({ pages: pageList, actions, onPage, onClose }: {
  pages: { id: string; label: string }[];
  actions: { id: string; label: string; run: () => unknown }[];
  onPage: (id: string) => void;
  onClose: () => void;
}) {
  const { t } = useT();
  const toast = useToast();
  const [q, setQ] = useState("");
  const [sel, setSel] = useState(0);
  const search = useRef<HTMLInputElement>(null);
  const list = useRef<HTMLDivElement>(null);
  useEffect(() => {
    const before = document.activeElement as HTMLElement | null;
    search.current?.focus();
    return () => before?.focus?.();
  }, []);
  const needle = q.trim().toLowerCase();
  const items = [
    ...pageList.filter((p) => !needle || p.label.toLowerCase().includes(needle) || p.id.includes(needle)).map((p) => ({ key: "p:" + p.id, label: p.label, group: t("cmd.pages"), run: () => onPage(p.id) })),
    ...actions.filter((a) => !needle || a.label.toLowerCase().includes(needle) || a.id.includes(needle)).map((a) => ({ key: "a:" + a.id, label: a.label, group: t("cmd.actions"), run: () => { onClose(); void Promise.resolve().then(a.run).catch(toast.fail); } })),
  ];
  useEffect(() => {
    list.current?.querySelector('[data-command-selected="true"]')?.scrollIntoView({ block: "nearest" });
  }, [sel]);
  return (
    <div className="fixed inset-0 z-40 bg-black/30" onMouseDown={onClose}>
      <div role="dialog" aria-modal="true" aria-label={t("cmd.placeholder")} data-command-palette
        className="glass absolute left-1/2 top-[12vh] w-[min(560px,92vw)] -translate-x-1/2 overflow-hidden rounded-[24px] p-2"
        onMouseDown={(e) => e.stopPropagation()}
        onKeyDown={(e) => handleDialogKeys(e, onClose)}>
        <div className="flex items-center gap-2 px-3 py-2">
          <Search size={16} className="text-muted" />
          <input ref={search} value={q} onChange={(e) => { setQ(e.target.value); setSel(0); }}
            aria-label={t("cmd.placeholder")} placeholder={t("cmd.placeholder")}
            className="w-full bg-transparent text-[15px] outline-none placeholder:text-muted"
            onKeyDown={(e) => {
              if (e.nativeEvent.isComposing) return;
              if (e.key === "ArrowDown") { e.preventDefault(); setSel((v) => Math.min(v + 1, Math.max(0, items.length - 1))); }
              else if (e.key === "ArrowUp") { e.preventDefault(); setSel((v) => Math.max(v - 1, 0)); }
              else if (e.key === "Enter") { e.preventDefault(); items[sel]?.run(); }
            }} />
        </div>
        <div ref={list} className="max-h-[50vh] overflow-y-auto">
          {items.map((it, i) => (
            <button key={it.key} data-command-selected={i === sel} onMouseEnter={() => setSel(i)} onClick={it.run}
              className={`flex h-10 w-full items-center gap-3 rounded-xl px-3 text-left text-[14.5px] ${i === sel ? "bg-accent/[0.16] font-semibold" : "text-fg/80"}`}>
              <span className="flex-1 truncate">{it.label}</span>
              <span className="text-[12px] text-muted">{it.group}</span>
            </button>
          ))}
        </div>
      </div>
    </div>
  );
}

// The sidebar-top mark: the usual grey-blue accent while disconnected,
// teal while connected (the --sub-active pair: #0d9488 on light,
// #2dd4bf on dark, with its matching on-colour for the glyph).
function Logo({ connected }: { connected: boolean }) {
  return (
    <span
      className={`flex h-11 w-11 shrink-0 items-center justify-center rounded-[14px] transition-colors ${
        connected ? "bg-[rgb(var(--sub-active))] text-[rgb(var(--sub-active-on))]" : "bg-accent text-bg"
      }`}
    >
      <LogoMark size={20} />
    </span>
  );
}

// Offline: Linker's background does not answer. In the app it reconnects
// by itself, shows how long it has tried, and after a while offers to
// restart Linker; in a browser (the CLI daemon, development) it also says
// how to start the daemon.
function Offline() {
  const { t } = useT();
  const { down } = useApp();
  const [inApp, setInApp] = useState<{ restart: boolean } | null>();
  const [now, setNow] = useState(Date.now());
  const [restart, setRestart] = useState<"idle" | "busy" | "failed">("idle");
  useEffect(() => {
    api.appInfo().then((v) => setInApp(v?.app ? { restart: v.restart } : null));
    const tick = setInterval(() => setNow(Date.now()), 1000);
    return () => clearInterval(tick);
  }, []);
  const secs = down ? Math.max(0, Math.round((now - down.since) / 1000)) : 0;
  const tries = down?.tries ?? 0;
  const progress = t("offline.progress", { s: secs, n: tries });
  if (inApp === undefined) return null; // asking the app, a moment
  if (!inApp) {
    const [before, after] = t("offline.body").split("{cmd}");
    return (
      <div className="flex flex-1 items-center justify-center p-8" role="alert">
        <div className="card max-w-sm p-6 text-center">
          <div className="text-[16px] font-semibold">{t("offline.title")}</div>
          <p className="mt-2 text-muted">
            {before}
            <code className="selectable rounded bg-fg/5 px-1 font-mono">linker daemon run</code>
            {after}
          </p>
          <p className="mt-3 flex items-center justify-center gap-1.5 text-[13px] text-muted">
            <Loader2 size={12} className="animate-spin" /> {progress}
          </p>
        </div>
      </div>
    );
  }
  const doRestart = async () => {
    setRestart("busy");
    try {
      await api.restartApp(); // the app quits and opens again
    } catch {
      setRestart("failed");
    }
  };
  return (
    <div className="flex flex-1 items-center justify-center p-8" role="alert">
      <div className="card max-w-sm p-6 text-center">
        <div className="text-[16px] font-semibold">{t("offline.appTitle")}</div>
        <p className="mt-2 flex items-center justify-center gap-1.5 text-[13.5px] text-muted">
          <Loader2 size={12} className="animate-spin" /> {progress}
        </p>
        {secs >= 30 && inApp.restart && (
          <div className="mt-4 space-y-2">
            <p className="text-[13.5px] leading-relaxed text-muted">{t("offline.restartBody")}</p>
            <button className="btn-primary" disabled={restart === "busy"} onClick={doRestart}>
              {restart === "busy" && <Loader2 size={13} className="animate-spin" />} {t(restart === "busy" ? "offline.restarting" : "offline.restart")}
            </button>
            {restart === "failed" && <p className="text-[13px] text-bad">{t("offline.restartFailed")}</p>}
          </div>
        )}
      </div>
    </div>
  );
}
