import { useCallback, useEffect, useMemo, useRef, useState, type ReactNode } from "react";
import {
  CircleAlert,
  Database,
  Inbox,
  Newspaper,
  Plus,
  PlugZap,
  Power,
  Puzzle,
  RefreshCw,
  TriangleAlert,
  type LucideIcon,
} from "lucide-react";
import { api } from "../lib/api";
import { compact } from "../lib/format";
import type { DataSource, SourceKind, SourcePreset } from "../lib/types";
import AddSourcePanel from "../components/sources/AddSourcePanel";
import SourceRow from "../components/sources/SourceRow";
import { Toast, btn, btnPrimary, errMsg, inputCls, type ToastMsg } from "../components/sources/ui";

const POLL_MS = 5000;
const SHORT_LIST = 10;

function StatTile({
  icon: Icon,
  label,
  value,
  sub,
  tone = "default",
}: {
  icon: LucideIcon;
  label: string;
  value: ReactNode;
  sub: ReactNode;
  tone?: "default" | "bad";
}) {
  return (
    <div className="card min-w-0 p-3 sm:p-4">
      <div className="flex items-center gap-1.5 text-[11px] font-semibold uppercase tracking-wider text-muted">
        <Icon className={`h-3.5 w-3.5 ${tone === "bad" ? "text-no" : ""}`} aria-hidden />
        <span className="truncate">{label}</span>
      </div>
      <div className={`num mt-1.5 text-2xl font-semibold ${tone === "bad" ? "text-no" : "text-ink"}`}>{value}</div>
      <div className="mt-0.5 truncate text-xs text-muted">{sub}</div>
    </div>
  );
}

const scrollToAdd = () => document.getElementById("add-source")?.scrollIntoView({ behavior: "smooth", block: "start" });

export default function Sources() {
  const [sources, setSources] = useState<DataSource[] | null>(null);
  const [listError, setListError] = useState<string | null>(null);
  const [kinds, setKinds] = useState<SourceKind[]>([]);
  const [presets, setPresets] = useState<SourcePreset[]>([]);
  const [metaLoading, setMetaLoading] = useState(true);
  const [metaError, setMetaError] = useState<string | null>(null);
  const [toast, setToast] = useState<ToastMsg | null>(null);
  const [justAdded, setJustAdded] = useState<string | null>(null);
  const [filter, setFilter] = useState("");
  const [showAll, setShowAll] = useState(false);

  const mounted = useRef(false);
  const gen = useRef(0); // bumped by local mutations so in-flight (stale) polls are dropped
  const inFlight = useRef(false);

  const load = useCallback(async (force = false) => {
    if (!mounted.current || (inFlight.current && !force)) return;
    inFlight.current = true;
    const g = gen.current;
    try {
      const list = await api.sources();
      if (mounted.current && g === gen.current) {
        setSources(list);
        setListError(null);
      }
    } catch (e) {
      if (mounted.current && g === gen.current) setListError(errMsg(e));
    } finally {
      inFlight.current = false;
    }
  }, []);

  // Poll the source list every 5s (paused while the tab is hidden).
  useEffect(() => {
    mounted.current = true;
    void load();
    const id = window.setInterval(() => {
      if (!document.hidden) void load();
    }, POLL_MS);
    const onVisible = () => {
      if (!document.hidden) void load();
    };
    document.addEventListener("visibilitychange", onVisible);
    return () => {
      mounted.current = false;
      window.clearInterval(id);
      document.removeEventListener("visibilitychange", onVisible);
    };
  }, [load]);

  const loadMeta = useCallback(async () => {
    setMetaLoading(true);
    setMetaError(null);
    const [k, p] = await Promise.allSettled([api.sourceKinds(), api.sourcePresets()]);
    if (k.status === "fulfilled") setKinds(k.value);
    if (p.status === "fulfilled") setPresets(p.value);
    const failed = k.status === "rejected" ? k : p.status === "rejected" ? p : null;
    setMetaError(failed ? errMsg(failed.reason) : null);
    setMetaLoading(false);
  }, []);

  useEffect(() => {
    void loadMeta();
  }, [loadMeta]);

  const notify = useCallback((tone: ToastMsg["tone"], text: string) => setToast({ id: Date.now(), tone, text }), []);

  useEffect(() => {
    if (!toast) return;
    const t = window.setTimeout(() => setToast(null), 3800);
    return () => window.clearTimeout(t);
  }, [toast]);

  useEffect(() => {
    if (!justAdded) return;
    const t = window.setTimeout(() => setJustAdded(null), 4000);
    return () => window.clearTimeout(t);
  }, [justAdded]);

  const kindMap = useMemo(() => new Map<string, SourceKind>(kinds.map((k) => [k.kind, k])), [kinds]);
  const isPull = useCallback((s: DataSource) => kindMap.get(s.kind)?.pull ?? s.kind !== "webhook", [kindMap]);

  /** Apply a server-returned source locally, then resync (and again shortly, to pick up the first fetch). */
  const upsert = useCallback(
    (s: DataSource) => {
      gen.current++;
      setSources((prev) => {
        const list = prev ?? [];
        return list.some((x) => x.id === s.id) ? list.map((x) => (x.id === s.id ? s : x)) : [...list, s];
      });
      void load(true);
      window.setTimeout(() => void load(true), 1500);
    },
    [load],
  );

  const remove = useCallback(
    (s: DataSource) => {
      gen.current++;
      setSources((prev) => (prev ?? []).filter((x) => x.id !== s.id));
      notify("ok", `Deleted ${s.name}`);
      void load(true);
    },
    [load, notify],
  );

  const onAdded = useCallback(
    (s: DataSource) => {
      upsert(s);
      setJustAdded(s.id);
      notify(
        "ok",
        `Added ${s.name}${!s.enabled ? " (disabled)" : isPull(s) ? " — fetching now" : " — push endpoint ready"}`,
      );
    },
    [upsert, notify, isPull],
  );

  /** Just added, then failing, then newest first. */
  const sorted = useMemo(() => {
    const rank = (s: DataSource) => (s.id === justAdded ? 0 : s.status === "error" ? 1 : 2);
    return sources
      ? [...sources].sort(
          (a, b) => rank(a) - rank(b) || Date.parse(b.createdAt) - Date.parse(a.createdAt) || a.name.localeCompare(b.name),
        )
      : null;
  }, [sources, justAdded]);
  const text = filter.trim().toLowerCase();
  const matching = (sorted ?? []).filter((s) =>
    `${s.name} ${s.kind} ${s.category ?? ""} ${s.url ?? ""} ${s.status}`.toLowerCase().includes(text),
  );
  const shown = showAll || text ? matching : matching.slice(0, SHORT_LIST);

  const stats = useMemo(() => {
    const list = sources ?? [];
    const pull = list.filter(isPull).length;
    return {
      total: list.length,
      pull,
      push: list.length - pull,
      enabled: list.filter((s) => s.enabled).length,
      items: list.reduce((n, s) => n + (s.itemCount || 0), 0),
      errors: list.filter((s) => s.status === "error").length,
    };
  }, [sources, isPull]);

  const ready = sources !== null;
  const dash = <span className="text-muted">—</span>;

  return (
    <div className="space-y-6">
      {/* header */}
      <header className="flex flex-col gap-4 sm:flex-row sm:items-end sm:justify-between">
        <div className="min-w-0">
          <div className="flex items-center gap-2.5">
            <span className="inline-flex h-9 w-9 shrink-0 items-center justify-center rounded-xl bg-accent/15 text-accent ring-1 ring-inset ring-accent/25">
              <PlugZap className="h-5 w-5" aria-hidden />
            </span>
            <h1 className="text-2xl font-semibold tracking-tight">Data sources</h1>
          </div>
          <p className="mt-2 max-w-3xl text-sm text-muted">
            Plug in any feed — RSS/Atom (The Verge, Washington Post…), a JSON endpoint from your own scraper, or push
            items via webhook. Items are auto-tagged with tickers, sentiment and linked markets.
          </p>
        </div>
        <button type="button" onClick={scrollToAdd} className={`${btnPrimary} self-start sm:self-auto`}>
          <Plus className="h-4 w-4" aria-hidden />
          Add source
        </button>
      </header>

      {/* stat tiles */}
      <section aria-label="Overview" className="grid grid-cols-2 gap-3 lg:grid-cols-4">
        <StatTile
          icon={Database}
          label="Sources"
          value={ready ? stats.total : dash}
          sub={ready ? `${stats.pull} pull · ${stats.push} push` : "Loading…"}
        />
        <StatTile
          icon={Power}
          label="Enabled"
          value={
            ready ? (
              <>
                {stats.enabled}
                <span className="text-base font-normal text-muted"> / {stats.total}</span>
              </>
            ) : (
              dash
            )
          }
          sub={ready ? (stats.total - stats.enabled > 0 ? `${stats.total - stats.enabled} paused` : "All live") : "Loading…"}
        />
        <StatTile
          icon={Newspaper}
          label="Items ingested"
          value={ready ? compact(stats.items) : dash}
          sub="Across all sources"
        />
        <StatTile
          icon={TriangleAlert}
          label="Errors"
          value={ready ? stats.errors : dash}
          sub={ready ? (stats.errors > 0 ? "Need attention" : "All healthy") : "Loading…"}
          tone={stats.errors > 0 ? "bad" : "default"}
        />
      </section>

      {/* source list */}
      <section aria-labelledby="sources-heading" className="space-y-3">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <h2 id="sources-heading" className="text-sm font-semibold uppercase tracking-wider text-muted">
            Connected sources {ready && <span className="num">({stats.total})</span>}
          </h2>
          <span className="inline-flex items-center gap-1.5 text-xs text-muted">
            <span
              aria-hidden
              className={`h-1.5 w-1.5 rounded-full ${listError ? "bg-no" : "animate-pulse bg-yes"}`}
            />
            {listError ? "Updates paused" : "Live · refreshes every 5s"}
          </span>
        </div>

        {stats.total > SHORT_LIST && (
          <input
            type="search"
            value={filter}
            onChange={(e) => setFilter(e.target.value)}
            placeholder="Find a source by name, category, website or status"
            aria-label="Find a source"
            className={inputCls}
          />
        )}

        {listError && (
          <div className="flex flex-col gap-2 rounded-xl border border-no/30 bg-no/10 px-3 py-2 text-sm text-no sm:flex-row sm:items-center sm:justify-between">
            <span className="flex min-w-0 items-start gap-2">
              <CircleAlert className="mt-0.5 h-4 w-4 shrink-0" aria-hidden />
              <span className="min-w-0 [overflow-wrap:anywhere]">Couldn't load sources: {listError}</span>
            </span>
            <button type="button" className={`${btn} self-start sm:self-auto`} onClick={() => void load(true)}>
              <RefreshCw className="h-3.5 w-3.5" aria-hidden />
              Retry
            </button>
          </div>
        )}

        {sorted === null ? (
          !listError && (
            <ul className="space-y-3" aria-busy="true" aria-label="Loading sources">
              {[0, 1, 2].map((i) => (
                <li key={i} className="card flex animate-pulse items-center gap-3 p-4">
                  <div className="h-10 w-10 shrink-0 rounded-xl bg-surface-2" />
                  <div className="flex-1 space-y-2">
                    <div className="h-3 w-1/3 rounded bg-surface-2" />
                    <div className="h-2.5 w-2/3 rounded bg-surface-2" />
                  </div>
                </li>
              ))}
            </ul>
          )
        ) : sorted.length === 0 ? (
          <div className="card flex flex-col items-center gap-3 px-6 py-10 text-center">
            <span className="inline-flex h-11 w-11 items-center justify-center rounded-xl bg-surface-2 text-muted">
              <Inbox className="h-5 w-5" aria-hidden />
            </span>
            <div>
              <p className="font-medium">No sources yet</p>
              <p className="mt-1 text-sm text-muted">
                Add a preset like The Verge in one click, or connect your own scraper.
              </p>
            </div>
            <button type="button" className={btnPrimary} onClick={scrollToAdd}>
              <Plus className="h-4 w-4" aria-hidden />
              Add your first source
            </button>
          </div>
        ) : (
          <>
            <ul className="space-y-3">
              {shown.map((s) => (
                <SourceRow
                  key={s.id}
                  source={s}
                  kind={kindMap.get(s.kind)}
                  highlight={s.id === justAdded}
                  onChange={upsert}
                  onDeleted={remove}
                  notify={notify}
                />
              ))}
            </ul>
            {matching.length === 0 && <p className="card p-6 text-center text-sm text-muted">No source matches “{filter}”.</p>}
            {!text && stats.total > SHORT_LIST && (
              <button type="button" className={`${btn} w-full`} onClick={() => setShowAll((v) => !v)}>
                {showAll ? "Show fewer" : `Show all ${stats.total} sources`}
              </button>
            )}
          </>
        )}
      </section>

      <AddSourcePanel
        kinds={kinds}
        presets={presets}
        sources={sources}
        metaLoading={metaLoading}
        metaError={metaError}
        onRetryMeta={() => void loadMeta()}
        onAdded={onAdded}
      />

      {/* developer hint */}
      <footer className="flex items-start gap-3 rounded-xl border border-dashed border-line p-4 text-sm text-muted">
        <Puzzle className="mt-0.5 h-4 w-4 shrink-0 text-accent" aria-hidden />
        <p className="min-w-0 [overflow-wrap:anywhere]">
          <span className="font-medium text-ink">New source type?</span> Add one Go file in{" "}
          <code className="rounded bg-surface-2 px-1 py-px font-mono text-[12px] text-ink">backend/internal/sources</code>{" "}
          that implements <code className="rounded bg-surface-2 px-1 py-px font-mono text-[12px] text-ink">Plugin</code>{" "}
          and calls <code className="rounded bg-surface-2 px-1 py-px font-mono text-[12px] text-ink">Register()</code> — it
          shows up here automatically. See{" "}
          <code className="rounded bg-surface-2 px-1 py-px font-mono text-[12px] text-ink">docs/DATA_SOURCES.md</code>.
        </p>
      </footer>

      <Toast toast={toast} onClose={() => setToast(null)} />
    </div>
  );
}
