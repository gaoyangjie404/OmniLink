import { useCallback, useEffect, useRef, useState, type CSSProperties } from "react";
import { Check, FileText, Link2, Loader2, QrCode, Rss, Upload } from "lucide-react";
import { api, LinkerError, type ImportResult, type ProfileImportResult, type Status } from "../api";
import { errorText } from "../errors";
import { useApp } from "../state";
import { useT } from "../i18n";
import { Modal, useToast } from "./ui";
import { ProfileImportPreview } from "./ProfileImportPreview";
import { isAutoGroup } from "../simple";
import { usePrivacy } from "../privacy";

// A single http(s) address pasted into the link box is almost always a
// subscription, not a node: offer to add it as one.
export function subscriptionURL(text: string): string | undefined {
  const s = text.trim();
  return /^https?:\/\/\S+$/i.test(s) && !/^https?:\/\/[^/@\s]+:[^/@\s]+@/i.test(s) ? s : undefined;
}

// A short name for a subscription from its address: the host without www.
export function subscriptionName(url: string): string {
  try {
    return new URL(url).hostname.replace(/^www\./, "");
  } catch {
    return "";
  }
}

// lineName names the line a change picked: "Fastest" for an automatic
// group, else the line's nickname or name.
export function lineName(status: Status | undefined, member: string, auto: string): string {
  if (isAutoGroup(status, member)) return auto;
  return status?.nicknames?.[member] || member;
}

const formats: Record<string, string> = { "uri-list": "imp.fmt.links", base64: "imp.fmt.base64", clash: "imp.fmt.clash", surge: "imp.fmt.surge" };

export function ImportDialog({ onClose, onDone, onSubscribe }: { onClose: () => void; onDone: () => void; onSubscribe?: (url: string) => void }) {
  const pv = usePrivacy();
  const toast = useToast();
  const { t } = useT();
  const { status, refresh } = useApp();
  const [text, setText] = useState("");
  const [preview, setPreview] = useState<ImportResult>();
  const [counts, setCounts] = useState<ProfileImportResult>();
  const file = useRef<HTMLInputElement>(null);
  const format = /^\s*\[\s*(proxy|proxy group|general|rule|host)\s*\]\s*(?:(?:#|;|\/\/).*)?$/im.test(text.replace(/^\uFEFF/, "")) ? "Surge" : /^\s*(proxy-groups|rules):/m.test(text) ? "Clash" : "nodes";
  const configuration = format !== "nodes";
  const [override, setOverride] = useState<string[]>([]);
  const changeText = (value:string) => {setText(value);setPreview(undefined);setCounts(undefined);setOverride([]);};
  const [busy, setBusy] = useState(false);
  const sub = subscriptionURL(text);
  const run = async (dry: boolean) => {
    setBusy(true);
    try {
      const result = format === "Surge" ? await api.importSurge(text,dry,override) : format === "Clash" ? await api.importClash(text,dry,override) : await api.importNodes(text,dry);
      const r: ImportResult = "proxies" in result ? {...result,format,imported:[],skipped:result.dropped} : result;
      if (dry) {setPreview(r);if ("proxies" in result) setCounts(result);}
      else {
        await refresh();
        const picked = result.selected ? lineName(status, result.selected.member, t("home.auto")) : "";
        const line = picked && picked !== t("home.auto") ? pv.name(picked) : picked;
        toast.ok(
          "proxies" in result
            ? line ? t("imp.configDoneSelected", { format, line }) : t("imp.configDone", { format })
            : line ? t("imp.doneSelected", { n: r.imported.length, line }) : t("imp.done", { n: r.imported.length }),
        );
        onDone();
      }
    } catch (e) {
      toast.fail(e);
    } finally {
      setBusy(false);
    }
  };
  return (
    <Modal
      title={t("imp.title")}
      onClose={onClose}
      footer={
        <>
          <button className="btn-ghost" disabled={!text.trim() || busy} onClick={() => run(true)}>
            {t("imp.preview")}
          </button>
          <button className="btn-primary" disabled={!text.trim() || busy || (configuration && !preview)} onClick={() => run(false)}>
            {busy && <Loader2 size={13} className="animate-spin" />} {t("imp.import")}
          </button>
        </>
      }
    >
      <p className="mb-2 text-[13px] text-muted">{t("imp.body")}</p>
      <button className="btn-ghost mb-2" disabled={busy} onClick={() => file.current?.click()}>{t("imp.file")}</button>
      <input ref={file} type="file" accept=".conf,.yaml,.yml,.txt" className="hidden" aria-label={t("imp.file")} onChange={async e => {const selected=e.target.files?.[0];if(selected){if(selected.size>8*1024*1024){toast.fail(t("backup.tooLarge"));}else{try{changeText(await selected.text());}catch{toast.fail(t("backup.readFailed"));}}}e.target.value="";}}/>
      {configuration && <p className="mb-2 text-[13px] text-warn" role="status">{t("imp.replace",{format})}</p>}
      <textarea
        autoFocus
        disabled={busy}
        className="field h-40 w-full resize-none py-2 font-mono text-[13px]"
        style={pv.privacy ? ({ WebkitTextSecurity: "disc" } as CSSProperties) : undefined}
        placeholder={"vless://…#US\ntrojan://…#HK"}
        value={text}
        onChange={(e) => {
          changeText(e.target.value);
        }}
      />
      {sub && (
        <div className="mt-3 flex items-start gap-2.5 rounded-lg bg-accent/[0.08] p-3 text-[13px]" role="status">
          <Rss size={14} className="mt-0.5 shrink-0 text-accent2" />
          <div className="min-w-0 flex-1">
            <div className="font-medium">{t("imp.looksLikeSub")}</div>
            <div className="mt-0.5 text-muted">{t("imp.looksLikeSubHint")}</div>
          </div>
          {onSubscribe && (
            <button className="btn-primary h-7 shrink-0 px-2.5 text-[13px]" onClick={() => onSubscribe(sub)}>
              {t("imp.addAsSub")}
            </button>
          )}
        </div>
      )}
      {counts ? (
        <ProfileImportPreview result={counts} override={override} onOverride={setOverride} />
      ) : (
        preview && (
          <div className="mt-3 rounded-lg bg-fg/[0.03] p-3 text-[13px]">
            <div className="font-medium">{t("imp.found", { n: preview.imported.length, format: formats[preview.format] ? t(formats[preview.format] as "imp.fmt.links") : preview.format })}</div>
            <div className="mt-1 text-muted">{preview.imported.map((n) => pv.name(n)).join(", ")}</div>
            {preview.skipped?.map((s, i) => (
              <div key={`${s.item}-${i}`} className="mt-1 text-bad">
                {t("imp.skipped", { item: pv.text(s.item), reason: pv.text(s.reason) })}
              </div>
            ))}
          </div>
        )
      )}
    </Modal>
  );
}

// The teal confirm button of the add dialog (mockup), in both themes.
const tealBtn =
  "btn bg-[rgb(var(--sub-active))] text-[rgb(var(--sub-active-on))] hover:opacity-90 disabled:opacity-50";

function fileBaseName(fileName: string): string {
  return fileName.replace(/\.ya?ml$/i, "");
}

// decodeQRImage reads a QR code from an image on this machine only: the
// picture is drawn to a canvas and decoded locally, never uploaded. A
// large screenshot is first scaled to a 1600px longest side (faster,
// and jsQR copes better); if that finds nothing, the original is tried.
async function decodeQRImage(blob: Blob): Promise<string | null> {
  let source: CanvasImageSource;
  let width: number;
  let height: number;
  let done = () => {};
  try {
    const bitmap = await createImageBitmap(blob);
    source = bitmap;
    width = bitmap.width;
    height = bitmap.height;
    done = () => bitmap.close();
  } catch {
    const url = URL.createObjectURL(blob);
    try {
      const img = new Image();
      await new Promise<void>((resolve, reject) => {
        img.onload = () => resolve();
        img.onerror = () => reject(new Error("image"));
        img.src = url;
      });
      source = img;
      width = img.naturalWidth;
      height = img.naturalHeight;
      done = () => URL.revokeObjectURL(url);
    } catch (e) {
      URL.revokeObjectURL(url);
      throw e;
    }
  }
  try {
    const { default: jsQR } = await import("jsqr");
    const attempt = (longest: number): string | null => {
      const scale = Math.min(1, longest / Math.max(width, height));
      const w = Math.max(1, Math.round(width * scale));
      const h = Math.max(1, Math.round(height * scale));
      const canvas = document.createElement("canvas");
      canvas.width = w;
      canvas.height = h;
      const ctx = canvas.getContext("2d", { willReadFrequently: true });
      if (!ctx) return null;
      ctx.drawImage(source, 0, 0, w, h);
      const pixels = ctx.getImageData(0, 0, w, h);
      return jsQR(pixels.data, w, h, { inversionAttempts: "attemptBoth" })?.data ?? null;
    };
    return attempt(1600) ?? (Math.max(width, height) > 1600 ? attempt(Math.max(width, height)) : null);
  } finally {
    done();
  }
}

type AddTab = "link" | "file" | "qr";

export function AddSubscriptionDialog({ onClose, onDone, initialURL = "" }: { onClose: () => void; onDone: () => void; initialURL?: string }) {
  const pv = usePrivacy();
  const toast = useToast();
  const { t } = useT();
  const { status, refresh } = useApp();
  const [tab, setTab] = useState<AddTab>("link");
  const [busy, setBusy] = useState<string>();
  // New nodes join the group a beginner's location choice controls.
  const group = status?.groups?.find((g) => g.type === "select")?.name ?? "Proxy";

  // Link tab. The preview is tied to the exact address it parsed:
  // editing the address invalidates it, so confirming always adds what
  // was previewed.
  const [name, setName] = useState("");
  const [url, setURL] = useState(initialURL);
  const [linkPreview, setLinkPreview] = useState<{ url: string; nodes: number; format: string }>();
  const [linkError, setLinkError] = useState<string>();
  // The name is optional: by default the subscription is named after its host.
  const fallback = subscriptionName(url.trim()) || t("sub.defaultName");

  // File tab.
  const [fileState, setFileState] = useState<{ fileName: string; content: string; nodes: number; format: string; suggested: string }>();
  const [fileName, setFileName] = useState("");
  const [fileError, setFileError] = useState<string>();
  const [fileDrag, setFileDrag] = useState(false);
  const fileInput = useRef<HTMLInputElement>(null);

  // QR tab.
  const [qrURL, setQrURL] = useState<string>();
  const [qrError, setQrError] = useState<string>();
  const [qrDrag, setQrDrag] = useState(false);
  const qrInput = useRef<HTMLInputElement>(null);

  const inlineError = (e: unknown) => (e instanceof LinkerError ? pv.text(errorText(e.body, t).text) : t("sub.fileReadError"));

  const added = async (n: string, ch: { selected?: { member: string } }) => {
    await refresh();
    const picked = ch.selected ? lineName(status, ch.selected.member, t("home.auto")) : "";
    toast.ok(ch.selected ? t("sub.addedSelected", { name: pv.name(n), line: picked !== t("home.auto") ? pv.name(picked) : picked }) : t("sub.addedToast", { name: pv.name(n) }));
    onDone();
  };

  const previewLink = async () => {
    const target = url.trim();
    setBusy("preview-link");
    setLinkError(undefined);
    try {
      const r = await api.previewSubscriptionLink(target);
      setLinkPreview({ url: target, nodes: r.nodes, format: r.format });
    } catch (e) {
      setLinkPreview(undefined);
      setLinkError(inlineError(e));
    } finally {
      setBusy(undefined);
    }
  };

  const addLink = async () => {
    setBusy("add-link");
    try {
      const n = name.trim() || fallback;
      await added(n, await api.addSubscription({ name: n, url: url.trim(), group, interval: "12h" }));
    } catch (e) {
      toast.fail(e);
    } finally {
      setBusy(undefined);
    }
  };

  const acceptFile = async (file: File) => {
    if (busy) return;
    setFileError(undefined);
    if (!/\.ya?ml$/i.test(file.name)) {
      setFileState(undefined);
      setFileError(t("sub.fileTypeError"));
      return;
    }
    if (file.size > 8 * 1024 * 1024) {
      setFileState(undefined);
      setFileError(t("sub.fileTooLarge"));
      return;
    }
    setBusy("preview-file");
    try {
      const content = await file.text();
      const r = await api.previewSubscriptionFile(file.name, content);
      const suggested = r.name || fileBaseName(file.name);
      setFileState({ fileName: file.name, content, nodes: r.nodes, format: r.format, suggested });
      setFileName(suggested);
    } catch (e) {
      setFileState(undefined);
      setFileError(e instanceof LinkerError ? inlineError(e) : t("sub.fileReadError"));
    } finally {
      setBusy(undefined);
    }
  };

  const addFile = async () => {
    if (!fileState) return;
    setBusy("add-file");
    try {
      const n = fileName.trim() || fileState.suggested;
      await added(n, await api.addSubscriptionFile({ name: n, file_name: fileState.fileName, content: fileState.content, group }));
    } catch (e) {
      toast.fail(e);
    } finally {
      setBusy(undefined);
    }
  };

  const acceptImage = useCallback(
    async (blob: Blob) => {
      if (busy) return;
      setTab("qr");
      setQrError(undefined);
      setQrURL(undefined);
      setBusy("qr");
      try {
        const text = (await decodeQRImage(blob))?.trim();
        if (!text) setQrError(t("sub.qrNotFound"));
        else if (!/^https:\/\//i.test(text)) setQrError(t("sub.qrNotHTTPS"));
        else setQrURL(text);
      } catch {
        setQrError(t("sub.qrImageError"));
      } finally {
        setBusy((b) => (b === "qr" ? undefined : b));
      }
    },
    [t, busy],
  );

  // Ctrl+V a screenshot anywhere in this dialog: an image on the
  // clipboard goes to the QR tab; text pastes as usual. The listener
  // lives only while the dialog is mounted.
  useEffect(() => {
    const onPaste = (e: ClipboardEvent) => {
      const item = [...(e.clipboardData?.items ?? [])].find((i) => i.type.startsWith("image/"));
      const file = item?.getAsFile();
      if (file) {
        e.preventDefault();
        acceptImage(file);
      }
    };
    window.addEventListener("paste", onPaste);
    return () => window.removeEventListener("paste", onPaste);
  }, [acceptImage]);

  const addQR = async () => {
    if (!qrURL) return;
    setBusy("add-qr");
    try {
      const n = subscriptionName(qrURL) || t("sub.defaultName");
      await added(n, await api.addSubscription({ name: n, url: qrURL, group, interval: "12h" }));
    } catch (e) {
      toast.fail(e);
    } finally {
      setBusy(undefined);
    }
  };

  const tabs: { id: AddTab; label: string; icon: typeof Link2 }[] = [
    { id: "link", label: t("sub.tabLink"), icon: Link2 },
    { id: "file", label: t("sub.tabFile"), icon: FileText },
    { id: "qr", label: t("sub.tabQR"), icon: QrCode },
  ];

  const dropProps = (setDrag: (v: boolean) => void, accept: (f: File) => void) => ({
    onDragOver: (e: React.DragEvent) => {
      e.preventDefault();
      setDrag(true);
    },
    onDragLeave: (e: React.DragEvent) => {
      if (!e.currentTarget.contains(e.relatedTarget as Node)) setDrag(false);
    },
    onDrop: (e: React.DragEvent) => {
      e.preventDefault();
      setDrag(false);
      const file = e.dataTransfer.files?.[0];
      if (file) accept(file);
    },
  });

  const dropClass = (drag: boolean) =>
    `flex cursor-pointer flex-col items-center justify-center rounded-2xl border border-dashed px-6 text-center transition-colors ${
      drag
        ? "border-[rgb(var(--sub-active))] bg-[rgb(var(--sub-active-bg))]"
        : "border-fg/25 hover:border-fg/40 hover:bg-fg/[0.02]"
    }`;

  const formatLabel = (format: string) => (formats[format] ? t(formats[format] as "imp.fmt.links") : format);
  // The recognised link is shown as scheme://host/… only: the token in
  // the path/query (everything outside the host) is never displayed,
  // privacy mode included.
  const qrShown = qrURL ? (() => { try { const x = new URL(qrURL); return `${x.protocol}//${x.host}/…`; } catch { return "https://…"; } })() : "";

  const footer =
    tab === "link" ? (
      <>
        <button className="btn-ghost" disabled={!!busy} onClick={onClose}>
          {t("sub.cancel")}
        </button>
        {linkPreview ? (
          <button className={tealBtn} data-dialog-primary disabled={!!busy} onClick={addLink}>
            {busy === "add-link" && <Loader2 size={13} className="animate-spin" />} {t("sub.confirmAdd")}
          </button>
        ) : (
          <button className="btn-primary" disabled={!!busy || !url.trim()} onClick={previewLink}>
            {busy === "preview-link" && <Loader2 size={13} className="animate-spin" />} {t("sub.preview")}
          </button>
        )}
      </>
    ) : tab === "file" ? (
      <>
        <button className="btn-ghost" disabled={!!busy} onClick={onClose}>
          {t("sub.cancel")}
        </button>
        <button className={tealBtn} data-dialog-primary disabled={!!busy || !fileState} onClick={addFile}>
          {busy === "add-file" && <Loader2 size={13} className="animate-spin" />} {t("sub.add")}
        </button>
      </>
    ) : (
      <>
        <button
          className="btn-ghost"
          disabled={!!busy}
          onClick={() => {
            setQrURL(undefined);
            setQrError(undefined);
            qrInput.current?.click();
          }}
        >
          {t("sub.qrRetry")}
        </button>
        <button className={tealBtn} data-dialog-primary disabled={!!busy || !qrURL} onClick={addQR}>
          {busy === "add-qr" && <Loader2 size={13} className="animate-spin" />} {t("sub.confirmAdd")}
        </button>
      </>
    );

  return (
    <Modal title={t("sub.addTitle")} onClose={onClose} footer={footer}>
      <div className="mb-4 grid grid-cols-3 gap-1 rounded-2xl bg-fg/[0.06] p-1" role="tablist" aria-label={t("sub.addTitle")}>
        {tabs.map(({ id, label, icon: Icon }) => (
          <button
            key={id}
            type="button"
            role="tab"
            aria-selected={tab === id}
            disabled={!!busy}
            onClick={() => setTab(id)}
            className={`flex h-9 items-center justify-center gap-1.5 rounded-xl text-[14px] transition-colors ${
              tab === id
                ? "bg-panel font-semibold text-[rgb(var(--sub-active-text))] shadow-[0_1px_4px_rgb(0_0_0/0.10)]"
                : "text-muted hover:text-fg"
            }`}
          >
            <Icon size={15} /> {label}
          </button>
        ))}
      </div>

      {tab === "link" && (
        <div className="min-h-[372px]" role="tabpanel">
          <div className="space-y-3">
            <label className="block">
              <span className="label">{t("sub.url")}</span>
              <input
                autoFocus
                className="field mt-1 w-full font-mono text-[13px]"
                type={pv.privacy ? "password" : "text"}
                placeholder="https://…"
                value={url}
                onChange={(e) => {
                  setURL(e.target.value);
                  if (linkPreview && linkPreview.url !== e.target.value.trim()) setLinkPreview(undefined);
                  setLinkError(undefined);
                }}
              />
              <span className="mt-1 block text-[12px] text-muted">{t("sub.urlHint")}</span>
            </label>
            <label className="block">
              <span className="label">{t("sub.name")}</span>
              <input
                className="field mt-1 w-full"
                type={pv.privacy ? "password" : "text"}
                placeholder={url.trim() ? (fallback === t("sub.defaultName") ? fallback : pv.host(fallback)) : t("sub.namePlaceholder")}
                value={name}
                onChange={(e) => setName(e.target.value)}
              />
              <span className="mt-1 block text-[12px] text-muted">{t("sub.nameOptional")}</span>
            </label>
          </div>
          <div className="mt-4 min-h-[60px]">
            {busy === "preview-link" ? (
              <div className="flex items-center gap-2 rounded-xl bg-fg/[0.03] p-3 text-[13px] text-muted" role="status">
                <Loader2 size={14} className="animate-spin" /> {t("sub.parsing")}
              </div>
            ) : linkError ? (
              <div className="rounded-xl bg-bad/10 p-3 text-[13px] text-bad" role="alert">
                {linkError}
              </div>
            ) : linkPreview ? (
              <div className="flex items-center gap-2.5 rounded-xl border border-[rgb(var(--sub-active)/0.35)] bg-[rgb(var(--sub-active-bg))] p-3 text-[13px]" role="status">
                <Check size={15} strokeWidth={3} className="shrink-0 text-[rgb(var(--sub-active-text))]" />
                <span className="font-medium">{t("sub.previewFound", { n: linkPreview.nodes })}</span>
                <span className="text-muted">· {formatLabel(linkPreview.format)}</span>
              </div>
            ) : null}
          </div>
        </div>
      )}

      {tab === "file" && (
        <div className="min-h-[372px]" role="tabpanel">
          <div
            {...dropProps(setFileDrag, acceptFile)}
            role="button"
            tabIndex={0}
            aria-label={t("sub.chooseFile")}
            onClick={() => fileInput.current?.click()}
            onKeyDown={(e) => {
              if (e.key === "Enter" || e.key === " ") {
                e.preventDefault();
                fileInput.current?.click();
              }
            }}
            className={`${dropClass(fileDrag)} h-[196px]`}
          >
            <Upload size={26} className="text-muted" />
            <div className="mt-3 font-semibold">{t("sub.fileDrop")}</div>
            <div className="mt-1.5 whitespace-pre-line text-[13px] leading-relaxed text-muted">{t("sub.fileDropHint")}</div>
            <span className="btn-ghost mt-4 h-8 px-4 text-[13px]">{t("sub.chooseFile")}</span>
          </div>
          <input
            ref={fileInput}
            type="file"
            accept=".yaml,.yml"
            className="hidden"
            aria-label={t("sub.chooseFile")}
            onChange={(e) => {
              const file = e.target.files?.[0];
              e.target.value = "";
              if (file) acceptFile(file);
            }}
          />
          <div className="mt-3 min-h-[64px]">
            {busy === "preview-file" ? (
              <div className="flex h-[64px] items-center gap-2 rounded-xl bg-fg/[0.03] p-3 text-[13px] text-muted" role="status">
                <Loader2 size={14} className="animate-spin" /> {t("sub.parsing")}
              </div>
            ) : fileError ? (
              <div className="flex min-h-[64px] items-center rounded-xl bg-bad/10 p-3 text-[13px] text-bad" role="alert">
                {fileError}
              </div>
            ) : fileState ? (
              <div className="flex items-center gap-3 rounded-xl border border-[rgb(var(--sub-active)/0.35)] bg-[rgb(var(--sub-active-bg))] p-3" role="status">
                <span className="flex h-10 w-10 shrink-0 items-center justify-center rounded-lg bg-[rgb(var(--sub-active))] text-[rgb(var(--sub-active-on))]">
                  <FileText size={18} />
                </span>
                <span className="min-w-0">
                  <span className="block truncate font-semibold">{pv.name(fileState.fileName)}</span>
                  <span className="block truncate text-[13px] text-muted">{t("sub.filePreviewLine", { n: fileState.nodes })}</span>
                </span>
              </div>
            ) : null}
          </div>
          <label className="mt-3 block">
            <span className="label">{t("sub.name")}</span>
            <input
              className="field mt-1 w-full"
              type={pv.privacy ? "password" : "text"}
              placeholder={fileState ? pv.name(fileState.suggested) : t("sub.namePlaceholder")}
              value={fileName}
              disabled={!fileState}
              onChange={(e) => setFileName(e.target.value)}
            />
            <span className="mt-1 block text-[12px] text-muted">{t("sub.fileNameHint")}</span>
          </label>
        </div>
      )}

      {tab === "qr" && (
        <div className="min-h-[372px]" role="tabpanel">
          <div
            {...dropProps(setQrDrag, (f) => acceptImage(f))}
            role="button"
            tabIndex={0}
            aria-label={t("sub.qrDrop")}
            onClick={() => qrInput.current?.click()}
            onKeyDown={(e) => {
              if (e.key === "Enter" || e.key === " ") {
                e.preventDefault();
                qrInput.current?.click();
              }
            }}
            className={`${dropClass(qrDrag)} h-[232px]`}
          >
            {busy === "qr" ? (
              <>
                <Loader2 size={40} className="animate-spin text-[rgb(var(--sub-active-text))]" />
                <div className="mt-4 font-semibold">{t("sub.qrRecognizing")}</div>
              </>
            ) : (
              <>
                <QrCode size={76} strokeWidth={1.1} className="text-fg" />
                <div className="mt-4 font-semibold">{t("sub.qrDrop")}</div>
                <div className="mt-1.5 whitespace-pre-line text-[13px] leading-relaxed text-muted">{t("sub.qrDropHint")}</div>
              </>
            )}
          </div>
          <input
            ref={qrInput}
            type="file"
            accept="image/*"
            className="hidden"
            aria-label={t("sub.qrDrop")}
            onChange={(e) => {
              const file = e.target.files?.[0];
              e.target.value = "";
              if (file) acceptImage(file);
            }}
          />
          <div className="mt-3 min-h-[56px]">
            {qrError ? (
              <div className="flex min-h-[56px] items-center rounded-xl bg-bad/10 p-3 text-[13px] text-bad" role="alert">
                {qrError}
              </div>
            ) : qrURL ? (
              <div className="flex min-h-[56px] items-center gap-2 rounded-xl border border-[rgb(var(--sub-active)/0.35)] bg-[rgb(var(--sub-active-bg))] p-3 text-[13px]" role="status">
                <Check size={15} strokeWidth={3} className="shrink-0 text-[rgb(var(--sub-active-text))]" />
                <span className="shrink-0 font-semibold text-[rgb(var(--sub-active-text))]">{t("sub.qrRecognized")}</span>
                <span className="min-w-0 truncate font-mono text-[13px]">{qrShown}</span>
                <span className="shrink-0 text-muted">{t("sub.qrLinkTag")}</span>
              </div>
            ) : null}
          </div>
          <p className="mt-2 text-[12px] leading-relaxed text-muted">{t("sub.qrHint")}</p>
        </div>
      )}
    </Modal>
  );
}
