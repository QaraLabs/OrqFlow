import { AlertTriangle } from "lucide-react";
import { useEffect, useState } from "react";

import { cn } from "@/lib/utils";

import type { SyncErrorNotice } from "./use-operator-runtime";

const TOAST_VISIBLE_MS = 4200;
const TOAST_FADE_MS = 450;

export function SyncErrorToast(props: { notice: SyncErrorNotice | null }) {
  const [activeNotice, setActiveNotice] = useState<SyncErrorNotice | null>(
    null,
  );
  const [isLeaving, setIsLeaving] = useState(false);

  useEffect(() => {
    if (!props.notice) {
      return;
    }

    setActiveNotice(props.notice);
    setIsLeaving(false);

    const fadeTimer = window.setTimeout(() => {
      setIsLeaving(true);
    }, TOAST_VISIBLE_MS);
    const hideTimer = window.setTimeout(() => {
      setActiveNotice(null);
      setIsLeaving(false);
    }, TOAST_VISIBLE_MS + TOAST_FADE_MS);

    return () => {
      window.clearTimeout(fadeTimer);
      window.clearTimeout(hideTimer);
    };
  }, [props.notice]);

  if (!activeNotice) {
    return null;
  }

  return (
    <div
      role="alert"
      aria-live="assertive"
      className={cn(
        "fixed top-4 right-4 z-50 flex w-[min(calc(100vw-2rem),22rem)] items-start gap-3 rounded-md border border-destructive/40 bg-background px-4 py-3 text-sm text-foreground shadow-lg transition-opacity duration-500",
        isLeaving ? "opacity-0" : "opacity-100",
      )}
    >
      <AlertTriangle className="mt-0.5 h-4 w-4 shrink-0 text-destructive" />
      <div className="min-w-0">
        <div className="font-medium text-destructive">{activeNotice.title}</div>
        <div className="mt-1 text-muted-foreground">{activeNotice.message}</div>
      </div>
    </div>
  );
}
