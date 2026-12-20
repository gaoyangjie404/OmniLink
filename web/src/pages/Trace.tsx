import { useCallback, useEffect, useRef, useState } from "react";
import { ArrowRight, CheckCircle2, Globe2, Loader2, Route, ShieldAlert, Stethoscope, XCircle } from "lucide-react";
import { api, type TraceFailure, type TraceResult } from "../api";
import { useApp } from "../state";
import { useT } from "../i18n";
import { usePrivacy } from "../privacy";
import { mainGroup } from "../simple";
import { Modal, PageHeader, useToast } from "../components/ui";

const chips = [
  { label: "ChatGPT", host: "chatgpt.com" },
  { label: "Google", host: "www.google.com" },
  { label: "YouTube", host: "www.youtube.com" },
  { label: "GitHub", host: "github.com" },
  { label: "百度", host: "www.baidu.com" },
];

type Tone = "good" | "warn" | "bad" | "muted";
const dot: Record<Tone, string> = { good: "bg-good", warn: "bg-warn", bad: "bg-bad", muted: "bg-muted/50" };

function Step({ title, tone, ms, children }: { title: string; tone: Tone; ms?: number; children: React.ReactNode }) {
  return (
    <div className="card min-w-0 p-4">
      <div className="flex items-center gap-2">
        <span className={`h-2 w-2 shrink-0 rounded-full ${dot[tone]}`} />
        <span className="truncate text-[13px] font-medium text-muted">{title}</span>
        {ms !== undefined && <span className="ml-auto shrink-0 text-[12px] tabular-nums text-muted">{ms} ms</span>}
      </div>
      <div className="mt-2 min-w-0 text-[14px] leading-snug">{children}</div>
    </div>
  );
}

function Badge({ tone, children }: { tone: Tone; children: React.ReactNode }) {
  const cls = {
    good: "bg-good/15 text-good",
    warn: "bg-warn/15 text-warn",
    bad: "bg-bad/15 text-bad",
    muted: "bg-fg/[0.07] text-muted",
  }[tone];
  return <span className={`inline-flex items-center gap-1 rounded-full px-2 py-0.5 text-[12px] font-medium ${cls}`}>{children}</span>;
}

export default function Trace() {
  const { t } = useT();
  const { status } = useApp();
  const pv = usePrivacy();
  const toast = useToast();
  const [input, setInput] = useState("chatgpt.com");
  const [busy, setBusy] = useState(false);
  const [result, setResult] = useState<TraceResult | null>(null);
  const [confirm, setConfirm] = useState<{ failure: TraceFailure; rule: string } | null>(null);
  const [fixing, setFixing] = useState(false);
  const ran = useRef(false);

  const run = useCallback(
    async (host: string) => {
      const h = host.trim();
      if (!h || busy) return;
      setBusy(true);
      try {
        setResult(await api.trace(h));
      } catch (e) {
        toast.fail(e);
      } finally {
        setBusy(false);
      }
    },
    [busy, toast],
  );

  useEffect(() => {
    if (ran.current) return;
    ran.current = true;
    void run("chatgpt.com");
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  const r = result;
  const viaLabel = r ? (r.via === "proxy" ? t("trace.viaProxy") : r.via === "reject" ? t("trace.viaReject") : t("trace.viaDirect")) : "";
  const verdictTone: Tone = !r ? "muted" : r.verdict === "ok" ? "good" : r.verdict === "off" ? "warn" : "bad";

  const fixRule = (f: TraceFailure): string => {
    const policy = f.fix === "direct" ? "DIRECT" : (mainGroup(status)?.name ?? "Proxy");
    if (/^\d{1,3}(?:\.\d{1,3}){3}$/.test(f.host)) return `IP-CIDR,${f.host}/32,${policy}`;
    if (f.host.includes(":")) return `IP-CIDR6,${f.host}/128,${policy}`;
    return `DOMAIN-SUFFIX,${f.host},${policy}`;
  };

  const applyFix = async () => {
    if (!confirm) return;
    setFixing(true);
    try {
      await api.addRule(confirm.rule);
      toast.ok(t("trace.fix.done", { host: pv.host(confirm.failure.host) }));
      setConfirm(null);
      if (r) void run(r.host);
    } catch (e) {
      toast.fail(e);
    } finally {
      setFixing(false);
    }
  };

  const segments = r
    ? [
        { label: t("trace.seg.dns"), ms: r.dns_ms },
        { label: t("trace.seg.connect"), ms: r.probe?.connect_ms },
        { label: t("trace.seg.tls"), ms: r.probe?.tls_ms },
        { label: t("trace.seg.ttfb"), ms: r.probe?.ttfb_ms },
      ]
    : [];
  const segTotal = segments.reduce((a, s) => a + (s.ms ?? 0), 0);
  const segColors = ["bg-accent", "bg-accent2", "bg-good", "bg-warn"];

  return (
    <div data-trace-page className="flex min-h-0 flex-1 flex-col">
      <PageHeader title={t("trace.title")} subtitle={t("trace.subtitle")} />
      <div className="flex-1 overflow-y-auto px-10 pb-10">
        <div className="flex flex-wrap items-center gap-2.5">
          <div className="relative min-w-[240px] flex-1 sm:max-w-md">
            <Globe2 size={16} className="pointer-events-none absolute left-3.5 top-1/2 -translate-y-1/2 text-muted" />
            <input
              className="field w-full pl-10"
              // Privacy mode: the typed domain is masked too.
              type={pv.privacy ? "password" : "text"}
              value={input}
              onChange={(e) => setInput(e.target.value)}
              onKeyDown={(e) => e.key === "Enter" && void run(input)}
              placeholder={t("trace.placeholder")}
              aria-label={t("trace.placeholder")}
              autoComplete="off"
              spellCheck={false}
            />
          </div>
          <button className="btn btn-primary" disabled={busy || !input.trim()} onClick={() => void run(input)}>
            {busy ? <Loader2 size={15} className="animate-spin" /> : <Stethoscope size={15} />}
            {busy ? t("trace.running") : t("trace.start")}
          </button>
          <div className="flex flex-wrap items-center gap-1.5">
            {chips.map((c) => (
              <button
                key={c.host}
                className="rounded-full bg-fg/[0.06] px-3 py-1.5 text-[13px] text-fg/80 transition-colors hover:bg-fg/[0.11] hover:text-fg"
                onClick={() => {
                  setInput(c.host);
                  void run(c.host);
                }}
              >
                {c.label}
              </button>
            ))}
            {r && r.failures.length > 0 && (
              <button
                className="rounded-full bg-warn/15 px-3 py-1.5 text-[13px] font-medium text-warn transition-colors hover:bg-warn/25"
                onClick={() => {
                  setInput(r.failures[0].host);
                  void run(r.failures[0].host);
                }}
              >
                {t("trace.recentFailed")}
              </button>
            )}
          </div>
        </div>

        {!r && !busy && <p className="mt-10 text-[14px] text-muted">{t("trace.empty")}</p>}
        {busy && !r && (
          <div className="mt-16 flex items-center gap-2 text-muted">
            <Loader2 size={18} className="animate-spin" /> {t("trace.running")}
          </div>
        )}

        {r && (
          <div className={busy ? "opacity-60 transition-opacity" : "transition-opacity"}>
            <h2 className="mb-3 mt-8 flex items-center gap-2 text-[15px] font-semibold">
              <Route size={16} className="text-accent2" /> {t("trace.path")}
              <span className="font-normal text-muted">
                {pv.host(r.host)}:{r.port}
              </span>
            </h2>
            <div className="grid grid-cols-1 gap-3 sm:grid-cols-2 xl:grid-cols-3 min-[1500px]:grid-cols-6">
              <Step title={t("trace.step.local")} tone={r.running ? "good" : "warn"}>
                <div className="truncate font-medium">{pv.host(r.host)}</div>
                <div className="mt-1.5 flex flex-wrap gap-1.5">
                  {r.listen && (
                    <Badge tone="muted">
                      {t("trace.listen")} {pv.text(r.listen)}
                    </Badge>
                  )}
                  {r.system_proxy && <Badge tone="muted">{t("trace.systemProxy")}</Badge>}
                  {r.tun && <Badge tone="muted">{t("trace.tun")}</Badge>}
                  {!r.running && <Badge tone="warn">{t("trace.notRunning")}</Badge>}
                </div>
              </Step>
              <Step title={t("trace.step.dns")} tone={r.dns ? (r.dns.live_error ? "warn" : "good") : "muted"} ms={r.dns_ms}>
                {r.dns ? (
                  <>
                    <div className="truncate font-medium" title={pv.text(r.dns.server)}>
                      {pv.text(r.dns.server)}
                    </div>
                    <div className="mt-1.5 flex flex-wrap gap-1.5">
                      <Badge tone="muted">{r.dns.step}</Badge>
                      {r.dns.fake_ip && <Badge tone="good">{t("trace.fakeIP")}</Badge>}
                      <Badge tone={r.dns.live ? "good" : "muted"}>{r.dns.live ? t("trace.liveAnswer") : t("trace.planOnly")}</Badge>
                    </div>
                    {r.dns.answers && r.dns.answers.length > 0 && (
                      <div className="mt-1.5 truncate text-[13px] text-muted">{r.dns.answers.map((a) => pv.text(a.data)).join(", ")}</div>
                    )}
                  </>
                ) : (
                  <span className="text-muted">—</span>
                )}
              </Step>
              <Step title={t("trace.step.rule")} tone={r.via === "reject" ? "bad" : r.uncertain ? "warn" : "good"}>
                <div className="break-all font-medium">{r.rule ? pv.text(r.rule) : t("trace.unknown")}</div>
                {r.uncertain && <div className="mt-1.5 text-[13px] text-warn">{t("trace.uncertain")}</div>}
              </Step>
              <Step title={t("trace.step.group")} tone={r.via === "reject" ? "bad" : "good"}>
                <div className="truncate font-medium">{r.policy ? pv.name(r.policy) : viaLabel}</div>
                {r.chain && r.chain.length > 1 && (
                  <div className="mt-1 flex flex-wrap items-center gap-1 text-[13px] text-muted">
                    {r.chain.map((c, i) => (
                      <span key={i} className="inline-flex items-center gap-1">
                        {i > 0 && <ArrowRight size={12} />}
                        {c === "DIRECT" || c === "REJECT" ? c : pv.name(c)}
                      </span>
                    ))}
                  </div>
                )}
              </Step>
              <Step title={t("trace.step.node")} tone={!r.running ? "warn" : r.via === "proxy" ? "good" : "muted"} ms={r.node_delay_ms}>
                {r.via === "proxy" ? (
                  <>
                    <div className="truncate font-medium">{r.node ? pv.name(r.node) : t("trace.unknown")}</div>
                    <div className="mt-1.5 flex flex-wrap gap-1.5">
                      {r.node_type && <Badge tone="muted">{r.node_type}</Badge>}
                      {r.core && <Badge tone="muted">{r.core}</Badge>}
                      {r.node_delay_ms !== undefined && (
                        <Badge tone="muted">
                          {t("trace.nodeDelay")} {r.node_delay_ms} ms
                        </Badge>
                      )}
                      {!r.running && <Badge tone="warn">{t("trace.notRunning")}</Badge>}
                    </div>
                  </>
                ) : (
                  <span className="text-muted">{viaLabel}</span>
                )}
              </Step>
              <Step title={t("trace.step.exit")} tone={!r.running ? "warn" : r.exit?.ip ? "good" : "muted"}>
                {r.via === "reject" ? (
                  <span className="text-muted">{viaLabel}</span>
                ) : r.exit?.ip ? (
                  <>
                    <div className="truncate font-medium tabular-nums">{pv.ip(r.exit.ip)}</div>
                    <div className="mt-1 truncate text-[13px] text-muted">
                      {pv.privacy ? "••••" : [r.exit.country, r.exit.city, r.exit.org].filter(Boolean).join(" · ")}
                    </div>
                  </>
                ) : (
                  <span className="text-muted">{r.running ? t("trace.exitUnknown") : t("trace.notRunning")}</span>
                )}
              </Step>
            </div>

            <div className="mt-3 grid grid-cols-1 gap-3 xl:grid-cols-2">
              <section className="card p-5">
                <div className="flex flex-wrap items-center gap-3">
                  {r.verdict === "ok" ? (
                    <CheckCircle2 size={26} className="text-good" />
                  ) : r.verdict === "off" ? (
                    <ShieldAlert size={26} className="text-warn" />
                  ) : (
                    <XCircle size={26} className="text-bad" />
                  )}
                  <div>
                    <div className="text-[19px] font-semibold leading-tight">{t(`trace.verdict.${r.verdict}` as "trace.verdict.ok")}</div>
                    <div className="text-[13px] text-muted">
                      {pv.host(r.host)}
                      {r.probe && (
                        <>
                          {" · "}
                          {t("trace.total")} {r.probe.total_ms} ms
                          {r.probe.status ? ` · ${t("trace.httpStatus", { status: r.probe.status })}` : ""}
                        </>
                      )}
                    </div>
                  </div>
                  <div className="ml-auto flex flex-wrap gap-1.5">
                    <Badge tone={verdictTone}>{viaLabel}</Badge>
                    {r.dns_leak_risk !== undefined &&
                      (r.dns_leak_risk ? <Badge tone="warn">{t("trace.dnsLeak")}</Badge> : <Badge tone="good">{t("trace.dnsSafe")}</Badge>)}
                  </div>
                </div>
                {r.probe?.error && <p className="mt-3 break-all text-[13px] text-bad">{pv.text(r.probe.error)}</p>}
              </section>

              <section className="card p-5">
                <h3 className="text-[15px] font-semibold">{t("trace.segments")}</h3>
                {segTotal > 0 ? (
                  <>
                    <div className="mt-3 flex h-3 overflow-hidden rounded-full bg-fg/[0.06]">
                      {segments.map(
                        (s, i) =>
                          s.ms !== undefined &&
                          s.ms > 0 && <div key={s.label} className={segColors[i]} style={{ width: `${(s.ms / segTotal) * 100}%` }} />,
                      )}
                    </div>
                    <div className="mt-3 flex flex-wrap gap-x-5 gap-y-1.5 text-[13px]">
                      {segments.map((s, i) => (
                        <span key={s.label} className="inline-flex items-center gap-1.5">
                          <span className={`h-2 w-2 rounded-full ${segColors[i]}`} />
                          {s.label}{" "}
                          <span className="tabular-nums text-muted">{s.ms !== undefined ? `${s.ms} ms` : t("trace.seg.unmeasured")}</span>
                        </span>
                      ))}
                    </div>
                  </>
                ) : (
                  <p className="mt-3 text-[14px] text-muted">{r.running ? t("trace.seg.unmeasured") : t("trace.notRunning")}</p>
                )}
              </section>
            </div>

            <section className="card mt-3 p-5">
              <h3 className="text-[15px] font-semibold">{t("trace.failures")}</h3>
              {r.failures.length === 0 ? (
                <p className="mt-2 text-[14px] text-muted">{t("trace.failuresEmpty")}</p>
              ) : (
                <ul className="mt-2 divide-y divide-line">
                  {r.failures.map((f) => (
                    <li key={`${f.host}-${f.via}`} className="flex flex-wrap items-center gap-x-3 gap-y-1.5 py-2.5">
                      <span className="min-w-0 flex-1 truncate font-medium">{pv.host(f.host)}</span>
                      <Badge tone={f.via === "reject" ? "bad" : "muted"}>
                        {f.via === "proxy" ? t("trace.viaProxy") : f.via === "reject" ? t("trace.viaReject") : t("trace.viaDirect")}
                      </Badge>
                      <span className="text-[13px] text-muted">{t("trace.times", { count: f.count })}</span>
                      {f.error && <span className="max-w-[260px] truncate text-[13px] text-muted">{pv.text(f.error)}</span>}
                      <button className="btn btn-ghost shrink-0" onClick={() => setConfirm({ failure: f, rule: fixRule(f) })}>
                        {t(`trace.fix.${f.fix}` as "trace.fix.proxy")}
                      </button>
                    </li>
                  ))}
                </ul>
              )}
            </section>
          </div>
        )}
      </div>

      {confirm && (
        <Modal
          title={t("trace.fix.confirmTitle")}
          onClose={() => setConfirm(null)}
          footer={
            <>
              <button className="btn btn-ghost" onClick={() => setConfirm(null)}>
                {t("trace.cancel")}
              </button>
              <button className="btn btn-primary" disabled={fixing} onClick={() => void applyFix()}>
                {fixing && <Loader2 size={15} className="animate-spin" />}
                {t("trace.fix.add")}
              </button>
            </>
          }
        >
          <p className="text-[14px] leading-relaxed">
            {t("trace.fix.confirmBody", { host: pv.host(confirm.failure.host), rule: pv.text(confirm.rule) })}
          </p>
        </Modal>
      )}
    </div>
  );
}
