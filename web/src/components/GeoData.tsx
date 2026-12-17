import { useEffect, useRef, useState } from "react";
import { api, type GeoDataStatus } from "../api";
import { useT } from "../i18n";
import { bytes } from "../format";

// useGeoData polls the geo database status while a download runs.
export function useGeoData() {
  const [geo, setGeo] = useState<GeoDataStatus>();
  const timer = useRef<number>();
  const load = () => api.geoData().then((v) => setGeo(v && typeof v === "object" ? v : undefined), () => {});
  useEffect(() => {
    load();
    return () => window.clearInterval(timer.current);
  }, []);
  useEffect(() => {
    window.clearInterval(timer.current);
    if (geo?.downloading) timer.current = window.setInterval(load, 500);
  }, [geo?.downloading]);
  const download = async () => {
    try {
      const v = await api.downloadGeoData();
      if (v && typeof v === "object") setGeo(v);
    } catch {
      load();
    }
  };
  return { geo, download, reload: load };
}

function progressText(geo: GeoDataStatus): string {
  if (geo.total) return `${Math.min(100, Math.round(((geo.done ?? 0) / geo.total) * 100))}%`;
  return bytes(geo.done ?? 0);
}

// GeoBanner is the in-place prompt shown when switching to mihomo
// without geo databases: download here, then the switch completes.
export function GeoBanner({ geo, onDownload, onCancel }: { geo: GeoDataStatus; onDownload: () => void; onCancel: () => void }) {
  const { t } = useT();
  return (
    <div className="border-b border-line/60 bg-warn/10 px-5 py-3.5" data-geo-banner>
      <div className="flex items-center justify-between gap-6">
        <div className="min-w-0">
          <div className="font-medium">{t("geo.needed")}</div>
          <div className="mt-0.5 text-[12px] text-muted">
            {geo.downloading ? t("geo.downloading", { progress: progressText(geo) }) : geo.error ? t("geo.failed", { error: geo.error }) : t("geo.needed.hint")}
          </div>
          {geo.downloading && geo.total ? (
            <div className="mt-2 h-1.5 w-64 overflow-hidden rounded bg-line">
              <div className="h-full bg-accent transition-all" style={{ width: progressText(geo) }} />
            </div>
          ) : null}
        </div>
        <div className="flex shrink-0 gap-2">
          {!geo.downloading && (
            <button className="btn-primary" onClick={onDownload} data-geo-download>
              {geo.error ? t("geo.retry") : t("geo.download")}
            </button>
          )}
          <button className="btn-ghost" onClick={onCancel}>
            {t("geo.cancel")}
          </button>
        </div>
      </div>
    </div>
  );
}

// GeoRow is the permanent Settings row under the core switcher.
export function GeoRow({ geo, onDownload }: { geo?: GeoDataStatus; onDownload: () => void }) {
  const { t, lang } = useT();
  if (!geo) return null;
  const hint = geo.downloading
    ? t("geo.downloading", { progress: progressText(geo) })
    : geo.error
      ? t("geo.failed", { error: geo.error })
      : geo.installed
        ? t("geo.installed", { date: geo.updated_at ? new Date(geo.updated_at).toLocaleDateString(lang) : "" })
        : t("geo.missing");
  return (
    <div className="flex items-center justify-between gap-6 border-b border-line/60 px-5 py-3.5 last:border-0" data-geo-row>
      <div className="min-w-0">
        <div className="font-medium">{t("geo.title")}</div>
        <div className="mt-0.5 text-[12px] text-muted">{hint}</div>
      </div>
      <button className="btn-ghost shrink-0" disabled={geo.downloading} onClick={onDownload} data-geo-download>
        {geo.downloading ? t("geo.downloadingShort") : geo.installed ? t("geo.update") : t("geo.download")}
      </button>
    </div>
  );
}
