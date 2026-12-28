import { useState } from "react";
import { Plus, X } from "lucide-react";
import { Modal, useToast } from "../components/ui";
import { useT } from "../i18n";
import { usePrivacy } from "../privacy";

type Site = { label: string; host: string };
const sitesKey = "linker.traceSites";

// Only the origin is probed. Never persist a pasted path or query.
function siteOrigin(input: string): string {
  const raw = input.trim();
  if (!raw || /[\\\s]/.test(raw) || /^[/?#]/.test(raw)) return "";
  try {
    const url = new URL(/^[a-z][a-z\d+.-]*:\/\//i.test(raw) ? raw : "https://" + raw);
    if (!["https:", "http:"].includes(url.protocol) || url.username || url.password || url.port === "0") return "";
    url.hostname = url.hostname.replace(/\.$/, "");
    const validPart = /^[a-z\d](?:[a-z\d-]{0,61}[a-z\d])?$/i;
    if (!url.hostname.startsWith("[") && !url.hostname.split(".").every((part) => validPart.test(part))) return "";
    return url.origin;
  } catch {
    return "";
  }
}

function storedSites(): Site[] {
  try {
    const stored: unknown = JSON.parse(localStorage.getItem(sitesKey) ?? "[]");
    if (Array.isArray(stored)) {
      return stored.filter((s) => s && typeof s.label === "string" && typeof s.host === "string" && s.host && siteOrigin(s.host) === s.host);
    }
  } catch {
    // Storage may be unavailable in a private window.
  }
  return [];
}

export function TraceSites({ defaults, busy, onRun }: { defaults: Site[]; busy: boolean; onRun: (host: string) => void }) {
  const { t } = useT();
  const pv = usePrivacy();
  const toast = useToast();
  const [sites, setSites] = useState<Site[]>(storedSites);
  const [draft, setDraft] = useState<Site | null>(null);
  const origin = draft && siteOrigin(draft.host);
  const duplicate = origin && [...defaults, ...sites].some((s) => siteOrigin(s.host) === origin);

  function save(next: Site[]) {
    try {
      localStorage.setItem(sitesKey, JSON.stringify(next));
    } catch {
      toast.info(t("trace.storageError"));
    }
    setSites(next);
  }

  function add() {
    if (!draft || !origin || duplicate || busy) return;
    save([...sites, { host: origin, label: draft.label.trim() || new URL(origin).host }]);
    setDraft(null);
    onRun(origin);
  }

  return (
    <>
      {[...defaults, ...sites].map((site, i) => {
        const custom = i >= defaults.length;
        const label = custom ? pv.name(site.label) : site.label;
        return (
          <span key={site.host} className="inline-flex max-w-full items-center rounded-full bg-fg/[0.06] text-[13px] text-fg/80">
            <button
              disabled={busy}
              className="max-w-[200px] truncate rounded-full px-3 py-1.5 transition-colors hover:bg-fg/[0.06] disabled:opacity-60"
              title={custom && !pv.privacy ? site.host : undefined}
              onClick={() => onRun(site.host)}
            >
              {label}
            </button>
            {custom && (
              <button
                className="mr-1 rounded-full p-1 text-muted hover:bg-bad/10 hover:text-bad"
                aria-label={t("home.site.remove", { name: label })}
                onClick={() => save(sites.filter((s) => s.host !== site.host))}
              >
                <X size={14} />
              </button>
            )}
          </span>
        );
      })}
      <button
        className="inline-flex items-center gap-1 rounded-full border border-dashed border-line px-3 py-1.5 text-[13px] text-accent2 hover:bg-accent/10"
        onClick={() => setDraft({ host: "", label: "" })}
      >
        <Plus size={14} /> {t("trace.addSite")}
      </button>
      {draft && (
        <Modal
          title={t("trace.addSite")}
          onClose={() => setDraft(null)}
          footer={
            <>
              <button className="btn btn-ghost" onClick={() => setDraft(null)}>{t("trace.cancel")}</button>
              <button className="btn btn-primary" disabled={!origin || !!duplicate || busy} onClick={add}>
                {t("trace.addAndRun")}
              </button>
            </>
          }
        >
          <label className="block text-[14px] font-medium">
            {t("trace.address")}
            <input
              className="field mt-2 w-full"
              type={pv.privacy ? "password" : "text"}
              autoComplete="off"
              spellCheck={false}
              placeholder="example.com"
              value={draft.host}
              onChange={(e) => setDraft({ ...draft, host: e.target.value })}
            />
          </label>
          <p className="mt-2 text-[13px] text-muted">{t("trace.siteHint")}</p>
          {draft.host.trim() && (!origin || duplicate) && (
            <p role="alert" className="mt-2 text-[13px] text-bad">{t(duplicate ? "trace.duplicate" : "trace.invalidSite")}</p>
          )}
          <label className="mt-4 block text-[14px] font-medium">
            {t("trace.siteName")}
            <input
              className="field mt-2 w-full"
              type={pv.privacy ? "password" : "text"}
              autoComplete="off"
              maxLength={48}
              placeholder={t("home.site.namePh")}
              value={draft.label}
              onChange={(e) => setDraft({ ...draft, label: e.target.value })}
            />
          </label>
        </Modal>
      )}
    </>
  );
}
