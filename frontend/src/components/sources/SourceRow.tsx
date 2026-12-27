import { useState, type ReactNode } from "react";
import { Link } from "react-router-dom";
import {
  ChevronDown,
  Clock,
  Eye,
  Layers,
  LoaderCircle,
  Newspaper,
  RefreshCw,
  Timer,
  Trash2,
  TriangleAlert,
  Webhook,
  type LucideIcon,
} from "lucide-react";
import { api } from "../../lib/api";
import { compact, timeAgo } from "../../lib/format";
import type { DataSource, SourceKind } from "../../lib/types";
import PushEndpoint from "./PushEndpoint";
import {
  InlineError,
  KindBadge,
  KindIcon,
  StatusBadge,
  Toggle,
  btn,
  btnDanger,
  btnDangerSolid,
  errMsg,
  fmtInterval,
} from "./ui";

type Busy = "toggle" | "refresh" | "delete" | null;

export interface SourceRowProps {
  source: DataSource;
  /** Plugin schema for this source's kind (undefined until /sources/kinds loads). */
  kind?: SourceKind;
  /** Just added: ring highlight; push sources open their endpoint box. */
  highlight?: boolean;
  onChange: (s: DataSource) => void;
  onDeleted: (s: DataSource) => void;
  notify: (tone: "ok" | "error", text: string) => void;
}

function Meta({ icon: Icon, label, children }: { icon: LucideIcon; label: string; children: ReactNode }) {
  return (
    <li className="inline-flex min-w-0 max-w-full items-center gap-1.5" title={label}>
      <Icon className="h-3.5 w-3.5 shrink-0 opacity-70" aria-hidden />
      <span className="sr-only">{label}: </span>
      <span className="min-w-0 truncate">{children}</span>
    </li>
  );
}

export default function SourceRow({ source: s, kind, highlight = false, onChange, onDeleted, notify }: SourceRowProps) {
  const pull = kind ? kind.pull : s.kind !== "webhook";
  const [busy, setBusy] = useState<Busy>(null);
  const [error, setError] = useState<string | null>(null);
  const [confirming, setConfirming] = useState(false);
  const [showPush, setShowPush] = useState(() => !pull && highlight);

  async function run(action: Exclude<Busy, null>, fn: () => Promise<void>) {
    setBusy(action);
    setError(null);
    try {
      await fn();
    } catch (e) {
      setError(errMsg(e));
    } finally {
      setBusy(null);
    }
  }

  const toggle = (enabled: boolean) =>
    run("toggle", async () => {
      onChange(await api.updateSource(s.id, { enabled }));
      notify(
        "ok",
        enabled
          ? `${s.name} enabled${pull ? " — fetching now" : " — accepting pushes"}`
          : `${s.name} disabled — its items were removed`,
      );
    });

  const refresh = () =>
    run("refresh", async () => {
      onChange(await api.refreshSource(s.id));
    });

  const remove = () =>
    run("delete", async () => {
      await api.deleteSource(s.id);
      onDeleted(s);
    });

  const fetched = s.lastFetchedAt ? timeAgo(s.lastFetchedAt) : null;
  const interval = pull ? (s.intervalSec > 0 ? `every ${fmtInterval(s.intervalSec)}` : "default interval") : "push";

  return (
    <li
      className={`card p-3 transition-shadow duration-700 sm:p-4 ${highlight ? "ring-2 ring-accent/50" : "ring-0"}`}
    >
      <div className="flex flex-col gap-3 md:flex-row md:items-start md:justify-between">
        {/* identity + meta */}
        <div className={`flex min-w-0 flex-1 gap-3 ${s.enabled ? "" : "opacity-70"}`}>
          <KindIcon kind={s.kind} />
          <div className="min-w-0 flex-1">
            <div className="flex min-w-0 flex-wrap items-center gap-x-2 gap-y-1">
              <h3 className="min-w-0 max-w-full truncate font-medium text-ink">{s.name}</h3>
              <KindBadge kind={s.kind} title={kind?.label} />
              <StatusBadge status={s.status} />
            </div>
            {s.url ? (
              <p className="mt-0.5 truncate font-mono text-xs text-muted" title={s.url}>
                {s.url}
              </p>
            ) : (
              <p className="mt-0.5 truncate text-xs text-muted">
                {s.options?.query ?? (pull ? "No URL needed" : "Receives items pushed to its ingest endpoint")}
              </p>
            )}
            <ul className="mt-2 flex flex-wrap items-center gap-x-4 gap-y-1 text-xs text-muted">
              <Meta icon={Layers} label="Category">
                {s.category || "Auto"}
              </Meta>
              <Meta icon={Clock} label={pull ? "Last fetched" : "Last push"}>
                {fetched ?? (pull ? "Never fetched" : "No pushes yet")}
              </Meta>
              <Meta icon={Newspaper} label="Items ingested">
                <span className="num text-ink">{compact(s.itemCount)}</span> items
              </Meta>
              <Meta icon={Timer} label="Poll interval">
                {interval}
              </Meta>
            </ul>
          </div>
        </div>

        {/* actions */}
        <div className="flex flex-wrap items-center gap-2 md:shrink-0 md:justify-end">
          <label className="mr-1 inline-flex cursor-pointer items-center gap-2 text-xs text-muted">
            <Toggle
              checked={s.enabled}
              onChange={toggle}
              disabled={busy !== null}
              label={s.enabled ? `Disable ${s.name}` : `Enable ${s.name}`}
            />
            <span className="hidden w-14 sm:inline">{busy === "toggle" ? "Saving…" : s.enabled ? "Enabled" : "Disabled"}</span>
          </label>

          {pull ? (
            <button
              type="button"
              className={btn}
              onClick={refresh}
              disabled={busy !== null || !s.enabled}
              title={s.enabled ? "Fetch now" : "Enable the source to refresh it"}
            >
              <RefreshCw className={`h-3.5 w-3.5 ${busy === "refresh" ? "animate-spin" : ""}`} aria-hidden />
              {busy === "refresh" ? "Refreshing" : "Refresh"}
            </button>
          ) : (
            <button
              type="button"
              className={btn}
              onClick={() => setShowPush((v) => !v)}
              aria-expanded={showPush}
            >
              <Webhook className="h-3.5 w-3.5" aria-hidden />
              Push endpoint
              <ChevronDown className={`h-3.5 w-3.5 transition-transform ${showPush ? "rotate-180" : ""}`} aria-hidden />
            </button>
          )}

          <Link to={`/explore?source=${encodeURIComponent(s.id)}`} className={btn}>
            <Eye className="h-3.5 w-3.5" aria-hidden />
            View items
          </Link>

          <button
            type="button"
            className={btnDanger}
            onClick={() => setConfirming(true)}
            disabled={busy !== null || confirming}
            aria-label={`Delete ${s.name}`}
            title="Delete source"
          >
            <Trash2 className="h-3.5 w-3.5" aria-hidden />
          </button>
        </div>
      </div>

      {s.status === "error" && s.lastError && (
        <div
          className="mt-3 flex items-start gap-2 rounded-lg border border-no/30 bg-no/[0.07] px-3 py-2 text-xs text-no"
          title={s.lastError}
        >
          <TriangleAlert className="mt-px h-3.5 w-3.5 shrink-0" aria-hidden />
          <span className="line-clamp-3 min-w-0 font-mono [overflow-wrap:anywhere]">{s.lastError}</span>
        </div>
      )}

      {error && (
        <div className="mt-3">
          <InlineError>{error}</InlineError>
        </div>
      )}

      {confirming && (
        <div className="mt-3 flex flex-col gap-2 rounded-lg border border-no/30 bg-no/10 p-3 text-sm sm:flex-row sm:items-center sm:justify-between">
          <p className="min-w-0 text-ink [overflow-wrap:anywhere]">
            Delete <span className="font-semibold">{s.name}</span>?{" "}
            <span className="text-muted">
              {s.itemCount > 0
                ? `Its ${compact(s.itemCount)} ingested items will be removed.`
                : "This can't be undone."}
            </span>
          </p>
          <div className="flex shrink-0 gap-2">
            <button type="button" className={btnDangerSolid} onClick={remove} disabled={busy === "delete"}>
              {busy === "delete" ? (
                <LoaderCircle className="h-3.5 w-3.5 animate-spin" aria-hidden />
              ) : (
                <Trash2 className="h-3.5 w-3.5" aria-hidden />
              )}
              Delete
            </button>
            <button type="button" className={btn} onClick={() => setConfirming(false)} disabled={busy === "delete"}>
              Cancel
            </button>
          </div>
        </div>
      )}

      {!pull && showPush && <PushEndpoint source={s} />}
    </li>
  );
}
