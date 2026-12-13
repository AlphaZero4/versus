import { useEffect, useRef, useState, type ReactNode } from "react";
import {
  Braces,
  Check,
  CircleAlert,
  CircleCheck,
  Copy,
  Plug,
  Rss,
  Sparkles,
  Webhook,
  X,
  type LucideIcon,
} from "lucide-react";
import type { SourceStatus } from "../../lib/types";

/* ---------- helpers ---------- */

export const errMsg = (e: unknown): string => (e instanceof Error ? e.message : String(e));

/** 600 -> "10m", 3600 -> "1h", 45 -> "45s" */
export function fmtInterval(sec: number): string {
  if (!Number.isFinite(sec) || sec <= 0) return "—";
  if (sec % 3600 === 0) return `${sec / 3600}h`;
  if (sec % 60 === 0) return `${sec / 60}m`;
  return `${sec}s`;
}

/* ---------- shared class strings ---------- */

const focus = "focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent/60";

export const btn = `inline-flex items-center justify-center gap-1.5 whitespace-nowrap rounded-lg border border-line bg-surface-2 px-2.5 py-1.5 text-xs font-medium text-ink transition-colors hover:border-accent/50 hover:text-accent disabled:pointer-events-none disabled:opacity-50 ${focus}`;
export const btnDanger = `inline-flex items-center justify-center gap-1.5 whitespace-nowrap rounded-lg border border-line bg-surface-2 px-2.5 py-1.5 text-xs font-medium text-muted transition-colors hover:border-no/50 hover:text-no disabled:pointer-events-none disabled:opacity-50 ${focus}`;
export const btnDangerSolid = `inline-flex items-center justify-center gap-1.5 whitespace-nowrap rounded-lg bg-no px-3 py-1.5 text-xs font-semibold text-white transition hover:brightness-110 disabled:pointer-events-none disabled:opacity-60 ${focus}`;
export const btnPrimary = `inline-flex items-center justify-center gap-1.5 whitespace-nowrap rounded-lg bg-accent px-3.5 py-2 text-sm font-semibold text-white shadow-lg shadow-accent/20 transition hover:brightness-110 disabled:pointer-events-none disabled:opacity-60 ${focus}`;
export const inputCls =
  "w-full min-w-0 rounded-lg border border-line bg-bg px-3 py-2 text-sm text-ink outline-none transition placeholder:text-muted/60 focus:border-accent/70 focus:ring-2 focus:ring-accent/25 aria-[invalid=true]:border-no/60";

/* ---------- kind visuals ---------- */

const KIND_ICONS: Record<string, LucideIcon> = { rss: Rss, json: Braces, webhook: Webhook, sample: Sparkles };
const KIND_TINT: Record<string, string> = {
  rss: "bg-warn/10 text-warn ring-warn/25",
  json: "bg-accent/10 text-accent ring-accent/25",
  webhook: "bg-yes/10 text-yes ring-yes/25",
  sample: "bg-violet-500/10 text-violet-300 ring-violet-400/25",
};

export const kindIcon = (kind: string): LucideIcon => KIND_ICONS[kind] ?? Plug;

export function KindIcon({ kind, size = "md" }: { kind: string; size?: "sm" | "md" }) {
  const Icon = kindIcon(kind);
  const tint = KIND_TINT[kind] ?? "bg-surface-2 text-muted ring-line";
  const box = size === "sm" ? "h-8 w-8 rounded-lg" : "h-10 w-10 rounded-xl";
  return (
    <span aria-hidden className={`inline-flex shrink-0 items-center justify-center ring-1 ring-inset ${box} ${tint}`}>
      <Icon className={size === "sm" ? "h-4 w-4" : "h-5 w-5"} />
    </span>
  );
}

export function KindBadge({ kind, title }: { kind: string; title?: string }) {
  return (
    <span
      title={title}
      className="inline-flex shrink-0 items-center rounded-md border border-line bg-surface-2 px-1.5 py-px font-mono text-[10px] font-semibold uppercase tracking-wider text-muted"
    >
      {kind}
    </span>
  );
}

/* ---------- status ---------- */

const STATUS: Record<SourceStatus, { label: string; dot: string; text: string }> = {
  ok: { label: "OK", dot: "bg-yes ring-yes/25", text: "text-yes" },
  error: { label: "Error", dot: "bg-no ring-no/25", text: "text-no" },
  disabled: { label: "Disabled", dot: "bg-muted ring-muted/20", text: "text-muted" },
  idle: { label: "Idle", dot: "bg-warn ring-warn/25", text: "text-warn" },
};

export function StatusBadge({ status }: { status: SourceStatus }) {
  const s = STATUS[status] ?? STATUS.idle;
  return (
    <span className={`inline-flex shrink-0 items-center gap-1.5 text-xs font-medium ${s.text}`}>
      <span aria-hidden className={`h-2 w-2 rounded-full ring-[3px] ${s.dot}`} />
      {s.label}
    </span>
  );
}

/* ---------- controls ---------- */

export function Toggle({
  checked,
  onChange,
  disabled = false,
  label,
}: {
  checked: boolean;
  onChange: (next: boolean) => void;
  disabled?: boolean;
  label: string;
}) {
  return (
    <button
      type="button"
      role="switch"
      aria-checked={checked}
      aria-label={label}
      title={label}
      disabled={disabled}
      onClick={() => onChange(!checked)}
      className={`relative inline-flex h-5 w-9 shrink-0 cursor-pointer items-center rounded-full border transition-colors disabled:cursor-not-allowed disabled:opacity-60 ${focus} ${
        checked ? "border-yes/60 bg-yes/80" : "border-line bg-surface-2"
      }`}
    >
      <span
        aria-hidden
        className={`inline-block h-3.5 w-3.5 rounded-full bg-white shadow transition-transform ${
          checked ? "translate-x-[18px]" : "translate-x-[2px]"
        }`}
      />
    </button>
  );
}

async function copyText(text: string): Promise<boolean> {
  try {
    if (navigator.clipboard && window.isSecureContext) {
      await navigator.clipboard.writeText(text);
      return true;
    }
  } catch {
    /* fall back below */
  }
  try {
    const ta = document.createElement("textarea");
    ta.value = text;
    ta.setAttribute("readonly", "");
    ta.style.position = "fixed";
    ta.style.opacity = "0";
    document.body.appendChild(ta);
    ta.select();
    const ok = document.execCommand("copy");
    document.body.removeChild(ta);
    return ok;
  } catch {
    return false;
  }
}

export function CopyButton({ text, label = "Copy" }: { text: string; label?: string }) {
  const [state, setState] = useState<"idle" | "ok" | "fail">("idle");
  const timer = useRef<number>();
  useEffect(() => () => window.clearTimeout(timer.current), []);

  const onClick = async () => {
    const ok = await copyText(text);
    setState(ok ? "ok" : "fail");
    window.clearTimeout(timer.current);
    timer.current = window.setTimeout(() => setState("idle"), 1600);
  };

  return (
    <button type="button" onClick={onClick} className={btn} aria-live="polite">
      {state === "ok" ? <Check className="h-3.5 w-3.5 text-yes" /> : <Copy className="h-3.5 w-3.5" />}
      {state === "ok" ? "Copied" : state === "fail" ? "Copy failed" : label}
    </button>
  );
}

export function InlineError({ children }: { children: ReactNode }) {
  return (
    <p
      role="alert"
      className="flex items-start gap-1.5 rounded-lg border border-no/30 bg-no/10 px-2.5 py-1.5 text-xs text-no"
    >
      <CircleAlert className="mt-px h-3.5 w-3.5 shrink-0" aria-hidden />
      <span className="min-w-0 [overflow-wrap:anywhere]">{children}</span>
    </p>
  );
}

/* ---------- toast ---------- */

export interface ToastMsg {
  id: number;
  tone: "ok" | "error";
  text: string;
}

export function Toast({ toast, onClose }: { toast: ToastMsg | null; onClose: () => void }) {
  return (
    <div
      aria-live="polite"
      className="pointer-events-none fixed inset-x-4 bottom-4 z-50 flex justify-center sm:inset-x-auto sm:bottom-6 sm:right-6"
    >
      {toast && (
        <div
          key={toast.id}
          role="status"
          className={`pointer-events-auto flex w-full max-w-sm items-start gap-2.5 rounded-xl border bg-surface/95 px-4 py-3 text-sm shadow-2xl shadow-black/50 backdrop-blur ${
            toast.tone === "ok" ? "border-yes/30" : "border-no/40"
          }`}
        >
          {toast.tone === "ok" ? (
            <CircleCheck className="mt-0.5 h-4 w-4 shrink-0 text-yes" aria-hidden />
          ) : (
            <CircleAlert className="mt-0.5 h-4 w-4 shrink-0 text-no" aria-hidden />
          )}
          <p className="min-w-0 flex-1 text-ink [overflow-wrap:anywhere]">{toast.text}</p>
          <button
            type="button"
            onClick={onClose}
            aria-label="Dismiss"
            className="-mr-1 rounded p-0.5 text-muted transition-colors hover:text-ink"
          >
            <X className="h-4 w-4" />
          </button>
        </div>
      )}
    </div>
  );
}
