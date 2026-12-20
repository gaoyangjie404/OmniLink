import { useState } from "react";
import { AppWindow } from "lucide-react";
import { api, type AppInfo, type Temporary } from "../api";
import { useApp } from "../state";
import { useT } from "../i18n";
import { usePrivacy } from "../privacy";
import { placeOf } from "../region";
import { Empty, PageHeader, PageLoad, usePoll, useToast } from "../components/ui";
import { HelperStaleNote } from "../components/Enhanced";
import { Flag } from "../components/Flag";
import { TempTag, useTempRules } from "../components/Duration";
import { changeText } from "../errors";
import { AppIcon } from "../components/AppIcon";
import { RouteControl, useRouteChoices } from "../components/RouteControl";

export default function Apps() {
  const { status, regions, refresh } = useApp();
  // In Global or Direct mode the per-app choices (rules) do not apply.
  const setAside = !!status?.running && status.mode !== "rule";
  const { t, lang } = useT();
  const pv = usePrivacy();
  const toast = useToast();
  const { data, error, reload } = usePoll(api.apps, 4000);
  const all = data?.apps ?? [];
  const [showBackground, setShowBackground] = useState(false);
  const hidden = all.filter((a) => a.background).length;
  const apps = showBackground ? all : all.filter((a) => !a.background);

  const { countries, lines } = useRouteChoices();

  // Temporary routes in force, shown on their rows.
  const temps = useTempRules();

  const set = async (a: AppInfo, via: string) => {
    if (via === a.route) return;
    try {
      await api.routeApp(a.name, via);
      const c = countries.find((x) => x.code === via);
      const l = lines.find((x) => `node:${x.name}` === via);
      toast.ok(
        l
          ? t("apps.set.country", { app: a.name, place: l.label })
          : c
            ? t("apps.set.country", { app: a.name, place: c.place })
            : t(`apps.set.${via as "follow" | "auto" | "direct"}`, { app: a.name }),
      );
      reload();
      temps.reload();
    } catch (e) {
      toast.fail(e);
    }
  };
  // A temporary route (chosen in the route menu) says when it ends.
  const setTemp = async (a: AppInfo, via: string, tmp: Temporary) => {
    try {
      toast.ok(changeText(await api.routeApp(a.name, via, tmp), t));
      reload();
      temps.reload();
    } catch (e) {
      toast.fail(e);
    }
  };

  return (
    <>
      <PageHeader title={t("apps.title")} subtitle={t("apps.subtitle")} />
      <div className="flex-1 space-y-4 overflow-y-auto px-10 pb-10">
        <HelperStaleNote />
        {setAside && (
          // Per-app choices are rules; Global and Direct set rules aside.
          <div className="card flex items-center gap-4 border-l-2 border-warn px-5 py-3.5">
            <p className="flex-1 text-[14px] leading-relaxed">{t(`apps.modeNotice.${status!.mode as "global" | "direct"}`)}</p>
            <button
              className="btn-ghost shrink-0"
              onClick={() =>
                api.setMode("rule").then(
                  () => (refresh(), toast.ok(t("apps.backToRuleDone"))),
                  toast.fail,
                )
              }
            >
              {t("apps.backToRule")}
            </button>
          </div>
        )}
        {!data ? (
          <PageLoad error={error} onRetry={reload} />
        ) : apps.length === 0 && hidden === 0 ? (
          <Empty icon={<AppWindow size={28} />} title={t("apps.empty")}>
            {status?.running ? t("apps.emptyOn") : t("apps.emptyOff")}
          </Empty>
        ) : apps.length > 0 ? (
          <div className={`card divide-y divide-line/70 transition-opacity ${setAside ? "opacity-55" : ""}`}>
            {apps.map((a) => {
              const p = a.via && a.via !== "DIRECT" ? placeOf(a.via, lang, regions[a.via]?.country, regions[a.via]?.city) : undefined;
              const via = a.via ? (p ? p.place : t("apps.viaDirect")) : "";
              return (
                <div key={a.path} className="flex items-center gap-4 px-5 py-3.5">
                  <AppIcon key={a.path} app={a} />
                  <div className="min-w-0 flex-1">
                    <div className="truncate text-[15px] font-medium">{a.name}</div>
                    {a.routes?.length ? (
                      // Where its open connections go now, by route: one app often
                      // talks to its server through a line and to a mainland
                      // service directly.
                      <div className="flex items-center gap-1.5 truncate text-[13px] text-muted">
                        {t("apps.now")}
                        {a.routes.map((r, i) => {
                          const hosts = r.hosts ?? [];
                          const rp = r.via !== "DIRECT" ? placeOf(r.via, lang, regions[r.via]?.country, regions[r.via]?.city) : undefined;
                          return (
                            <span key={r.via} className="flex shrink-0 items-center gap-1" title={hosts.map((h) => pv.host(h)).join(", ")}>
                              {i > 0 && <span className="text-fg/25">·</span>}
                              {rp && !pv.privacy && <Flag code={rp.code} size={13} />}
                              {rp ? (pv.privacy ? "••••" : rp.place) : t("apps.viaDirect")}
                              <span className="tabular-nums text-fg/40">{r.count}</span>
                              {!rp && hosts[0] && <span className="text-fg/40">({pv.host(hosts[0])})</span>}
                            </span>
                          );
                        })}
                      </div>
                    ) : (
                      <div className="flex items-center gap-1 truncate text-[13px] text-muted">
                        {via && t("apps.now")}
                        {p && !pv.privacy && <Flag code={p.code} size={13} />}
                        {via && ` ${pv.privacy && p ? "••••" : via}`}
                        {a.last_host && ` · ${pv.host(a.last_host)}`}
                      </div>
                    )}
                  </div>
                  {temps.find(`app:${a.name}`) && <TempTag rule={temps.find(`app:${a.name}`)!} onChanged={() => (reload(), temps.reload())} />}
                  <RouteControl
                    route={a.route ?? "follow"}
                    countries={countries}
                    lines={lines}
                    onChange={(v) => set(a, v)}
                    onTemporary={(v, tmp) => setTemp(a, v, tmp)}
                    noTemporary={["follow"]}
                  />
                </div>
              );
            })}
          </div>
        ) : null}
        {hidden > 0 && (
          <button className="px-1 text-[14px] text-accent2 hover:underline" onClick={() => setShowBackground((v) => !v)}>
            {showBackground ? t("apps.hideBackground") : t("apps.showBackground", { n: hidden })}
          </button>
        )}
        <p className="px-1 text-[13px] leading-relaxed text-muted">{t("apps.note")}</p>
      </div>
    </>
  );
}
