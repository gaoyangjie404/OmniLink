import {
  api,
  LinkerError,
  type Change,
} from "../api";
import { changeText } from "../errors";
import { dateLocale, useT } from "../i18n";
import { useApp } from "../state";
import { useToast } from "./ui";

// ---- Undo: the recovery point a change saved ----

// useUndoToast says what a change did, with an Undo that restores the
// recovery point the change saved first (backup_id in the change; Settings ›
// Backup & restore keeps them all), named by its time so the person knows
// what Undo goes back to.
export function useUndoToast(after: () => void) {
  const { t, lang } = useT();
  const toast = useToast();
  const { refresh } = useApp();
  return async (ch: Change) => {
    const text = changeText(ch, t);
    const point = ch.backup_id && ch.backup_at ? { id: ch.backup_id, created_at: ch.backup_at } : undefined;
    if (!point) {
      toast.ok(text);
      return;
    }
    const time = new Date(point.created_at).toLocaleTimeString(dateLocale(lang));
    const id = point.id;
    toast.ok(text, {
      hint: t("ovr.undoHint", { time, change: text }),
      action: {
        label: t("ovr.undo"),
        run: async () => {
          try {
            // Only while nothing changed since: an Undo of this change must
            // not also undo later ones (Backup & restore shows those).
            const pv = await api.previewRestore({ backup_id: id, expect_revision: ch.revision });
            if (!pv.can_apply) throw new Error(pv.issues.join("; ") || t("ovr.undoFailed"));
            await api.restoreBackup(pv.preview_id);
            toast.ok(t("ovr.undone", { time }));
          } catch (e) {
            toast.fail(e instanceof LinkerError && e.body.error === "conflict" ? new Error(t("ovr.undoChanged")) : e);
          } finally {
            refresh();
            after();
          }
        },
      },
    });
  };
}
