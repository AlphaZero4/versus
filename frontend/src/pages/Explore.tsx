import { useEffect, useMemo, useState } from "react";
import { Link, useSearchParams } from "react-router-dom";
import { Newspaper, Plug, Radio, Search as SearchIcon, TrendingUp, X } from "lucide-react";
import { api } from "../lib/api";
import type { DataSource, NewsItem, Trend } from "../lib/types";
import { CATEGORIES, signed, timeAgo } from "../lib/format";
import NewsCard from "../components/NewsCard";
import TrendCard from "../components/TrendCard";

const ALL = "All";
const NEWS_POLL_MS = 15_000;
const TREND_POLL_MS = 60_000;

const sameCat = (a: string | undefined, b: string) => (a ?? "").toLowerCase() === b.toLowerCase();
const errMsg = (e: unknown) => (e instanceof Error ? e.message : String(e));

export default function Explore() {
  const [params, setParams] = useSearchParams();
  const sourceId = params.get("source") ?? "";

  const [trendCat, setTrendCat] = useState(ALL);
  const [newsCat, setNewsCat] = useState(ALL);
  const [qInput, setQInput] = useState("");
  const [q, setQ] = useState("");

  const [trends, setTrends] = useState<Trend[] | null>(null);
  const [news, setNews] = useState<NewsItem[] | null>(null);
  const [newsError, setNewsError] = useState<string | null>(null);
  const [sources, setSources] = useState<DataSource[]>([]);
  const [updatedAt, setUpdatedAt] = useState<string | null>(null);
  const [, setNow] = useState(0); // re-render so "updated Xs ago" stays fresh

  // debounce the news search box
  useEffect(() => {
    const t = window.setTimeout(() => setQ(qInput.trim()), 300);
    return () => window.clearTimeout(t);
  }, [qInput]);

  // data sources for the dropdown + header stat
  useEffect(() => {
    let cancelled = false;
    const load = () =>
      api
        .sources()
        .then((s) => {
          if (!cancelled) setSources(s);
        })
        .catch(() => {});
    load();
    const id = window.setInterval(load, TREND_POLL_MS);
    return () => {
      cancelled = true;
      window.clearInterval(id);
    };
  }, []);

  // trending topics (filtered client-side by category)
  useEffect(() => {
    let cancelled = false;
    const load = () =>
      api
        .trends()
        .then((t) => {
          if (!cancelled) setTrends([...t].sort((a, b) => b.score - a.score));
        })
        .catch(() => {
          if (!cancelled) setTrends((prev) => prev ?? []);
        });
    load();
    const id = window.setInterval(load, TREND_POLL_MS);
    return () => {
      cancelled = true;
      window.clearInterval(id);
    };
  }, []);

  // live news feed, polled
  useEffect(() => {
    let cancelled = false;
    const filters = {
      category: newsCat === ALL ? undefined : newsCat,
      sourceId: sourceId || undefined,
      q: q || undefined,
      limit: 60,
    };
    const load = () =>
      api
        .news(filters)
        .then((items) => {
          if (cancelled) return;
          setNews(items);
          setNewsError(null);
          setUpdatedAt(new Date().toISOString());
        })
        .catch((e: unknown) => {
          if (cancelled) return;
          setNewsError(errMsg(e));
          setNews((prev) => prev ?? []);
        });
    load();
    const id = window.setInterval(load, NEWS_POLL_MS);
    return () => {
      cancelled = true;
      window.clearInterval(id);
    };
  }, [newsCat, sourceId, q]);

  useEffect(() => {
    const id = window.setInterval(() => setNow((n) => n + 1), 5_000);
    return () => window.clearInterval(id);
  }, []);

  const shownTrends = useMemo(
    () => (trends ?? []).filter((t) => trendCat === ALL || sameCat(t.category, trendCat)),
    [trends, trendCat],
  );

  const shownNews = useMemo(
    () => (news ?? []).filter((n) => newsCat === ALL || sameCat(n.category, newsCat)),
    [news, newsCat],
  );

  const activeSources = sources.filter((s) => s.enabled && s.status !== "disabled").length;
  const avgSentiment = shownNews.length
    ? shownNews.reduce((sum, n) => sum + (Number.isFinite(n.sentiment) ? n.sentiment : 0), 0) / shownNews.length
    : 0;
  const sentimentTone = avgSentiment > 0.15 ? "text-yes" : avgSentiment < -0.15 ? "text-no" : "text-ink";
  const selectedSource = sources.find((s) => s.id === sourceId);

  const setSource = (id: string) =>
    setParams(
      (prev) => {
        const next = new URLSearchParams(prev);
        if (id) next.set("source", id);
        else next.delete("source");
        return next;
      },
      { replace: true },
    );

  return (
    <div className="flex w-full min-w-0 flex-col gap-8">
      {/* header */}
      <header className="flex flex-col gap-4 lg:flex-row lg:items-end lg:justify-between">
        <div className="min-w-0">
          <h1 className="text-2xl font-bold tracking-tight sm:text-3xl">Trends &amp; News</h1>
          <p className="mt-1 text-sm text-muted">
            What the world is searching and reading right now — the raw inputs behind every market.
          </p>
        </div>
        <div className="grid grid-cols-3 gap-2 sm:gap-3">
          <Stat label="Items shown" value={news === null ? "—" : String(shownNews.length)} />
          <Stat
            label="Active sources"
            value={sources.length ? `${activeSources}/${sources.length}` : "—"}
            to="/sources"
          />
          <Stat
            label="Avg sentiment"
            value={shownNews.length ? signed(avgSentiment, 2) : "—"}
            valueClass={shownNews.length ? sentimentTone : undefined}
          />
        </div>
      </header>

      {/* trending topics */}
      <section className="flex min-w-0 flex-col gap-3">
        <div className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
          <h2 className="flex items-center gap-2 text-lg font-semibold">
            <TrendingUp size={18} className="text-accent" aria-hidden="true" />
            Trending topics
            {trends && <span className="num text-sm font-normal text-muted">{shownTrends.length}</span>}
          </h2>
          <CategoryChips value={trendCat} onChange={setTrendCat} label="Trend category" />
        </div>
        {trends === null ? (
          <div className="grid grid-cols-1 gap-3 min-[420px]:grid-cols-2 lg:grid-cols-4" aria-hidden="true">
            {Array.from({ length: 8 }, (_, i) => (
              <div key={i} className="card h-[132px] animate-pulse bg-surface-2/50" />
            ))}
          </div>
        ) : shownTrends.length === 0 ? (
          <div className="card p-8 text-center text-sm text-muted">No trending topics in {trendCat} right now.</div>
        ) : (
          <div className="grid grid-cols-1 gap-3 min-[420px]:grid-cols-2 lg:grid-cols-4">
            {shownTrends.slice(0, 16).map((t) => (
              <TrendCard key={t.id} trend={t} />
            ))}
          </div>
        )}
      </section>

      {/* live news */}
      <section className="flex min-w-0 flex-col gap-3">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <h2 className="flex items-center gap-2 text-lg font-semibold">
            <Newspaper size={18} className="text-accent" aria-hidden="true" />
            Live news
          </h2>
          <LiveIndicator error={newsError} updatedAt={updatedAt} />
        </div>

        <div className="card flex flex-col gap-3 p-3">
          <div className="flex flex-col gap-2 sm:flex-row">
            <div className="relative min-w-0 flex-1">
              <SearchIcon
                size={16}
                className="pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 text-muted"
                aria-hidden="true"
              />
              <input
                type="search"
                value={qInput}
                onChange={(e) => setQInput(e.target.value)}
                placeholder="Filter headlines…"
                aria-label="Filter news"
                className="h-10 w-full rounded-lg border border-line bg-bg pl-9 pr-3 text-sm outline-none placeholder:text-muted/70 focus:border-accent/70"
              />
            </div>
            <div className="relative sm:w-64">
              <Plug
                size={15}
                className="pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 text-muted"
                aria-hidden="true"
              />
              <select
                value={sourceId}
                onChange={(e) => setSource(e.target.value)}
                aria-label="Data source"
                className="h-10 w-full appearance-none rounded-lg border border-line bg-bg pl-9 pr-8 text-sm outline-none focus:border-accent/70"
              >
                <option value="">All sources</option>
                {sourceId && !selectedSource && <option value={sourceId}>{sourceId}</option>}
                {sources.map((s) => (
                  <option key={s.id} value={s.id}>
                    {s.name}
                    {s.enabled ? "" : " (disabled)"} · {s.itemCount}
                  </option>
                ))}
              </select>
              <span className="pointer-events-none absolute right-3 top-1/2 -translate-y-1/2 text-xs text-muted">▾</span>
            </div>
          </div>
          <CategoryChips value={newsCat} onChange={setNewsCat} label="News category" />
          {sourceId && (
            <div className="flex flex-wrap items-center gap-2 text-xs text-muted">
              Showing items from
              <span className="inline-flex items-center gap-1 rounded-full bg-accent/15 px-2 py-0.5 font-medium text-accent">
                {selectedSource?.name ?? sourceId}
                <button
                  type="button"
                  onClick={() => setSource("")}
                  className="rounded-full hover:text-ink"
                  aria-label="Clear source filter"
                >
                  <X size={12} />
                </button>
              </span>
            </div>
          )}
        </div>

        {news === null ? (
          <div className="grid gap-3 lg:grid-cols-2" aria-hidden="true">
            {Array.from({ length: 6 }, (_, i) => (
              <div key={i} className="card h-32 animate-pulse bg-surface-2/50" />
            ))}
          </div>
        ) : shownNews.length === 0 ? (
          <div className="card flex flex-col items-center gap-2 p-10 text-center">
            <Newspaper size={28} className="text-muted" aria-hidden="true" />
            <p className="font-semibold">{newsError ? "Couldn't load news" : "No news matches these filters"}</p>
            <p className="text-sm text-muted">
              {newsError ?? "Try another category or source, or "}
              {!newsError && (
                <Link to="/sources" className="text-accent hover:underline">
                  add a data source
                </Link>
              )}
            </p>
          </div>
        ) : (
          <div className="grid gap-3 lg:grid-cols-2">
            {shownNews.map((n) => (
              <NewsCard key={n.id} item={n} />
            ))}
          </div>
        )}
      </section>
    </div>
  );
}

function Stat({ label, value, valueClass, to }: { label: string; value: string; valueClass?: string; to?: string }) {
  const body = (
    <>
      <div className="truncate text-[10px] font-medium uppercase tracking-wider text-muted sm:text-[11px]">{label}</div>
      <div className={`num mt-0.5 text-lg font-semibold sm:text-xl ${valueClass ?? "text-ink"}`}>{value}</div>
    </>
  );
  const cls = "card min-w-0 px-3 py-2 sm:min-w-[120px] sm:px-4";
  return to ? (
    <Link to={to} className={`${cls} transition-colors hover:border-accent/50`}>
      {body}
    </Link>
  ) : (
    <div className={cls}>{body}</div>
  );
}

function CategoryChips({ value, onChange, label }: { value: string; onChange: (v: string) => void; label: string }) {
  return (
    <div className="-mx-1 min-w-0 overflow-x-auto px-1 pb-0.5" role="group" aria-label={label}>
      <div className="flex w-max gap-1.5">
        {[ALL, ...CATEGORIES].map((c) => (
          <button
            key={c}
            type="button"
            onClick={() => onChange(c)}
            aria-pressed={value === c}
            className={`whitespace-nowrap rounded-full px-3 py-1 text-xs font-medium transition-colors ${
              value === c
                ? "bg-accent text-white"
                : "bg-surface-2 text-muted hover:bg-surface-2/70 hover:text-ink"
            }`}
          >
            {c}
          </button>
        ))}
      </div>
    </div>
  );
}

function LiveIndicator({ error, updatedAt }: { error: string | null; updatedAt: string | null }) {
  if (error) {
    return (
      <span className="inline-flex items-center gap-1.5 text-xs text-warn" title={error}>
        <Radio size={13} aria-hidden="true" /> Reconnecting…
      </span>
    );
  }
  return (
    <span className="inline-flex items-center gap-2 text-xs text-muted">
      <span className="relative flex h-2 w-2" aria-hidden="true">
        <span className="absolute inline-flex h-full w-full animate-ping rounded-full bg-yes opacity-75" />
        <span className="relative inline-flex h-2 w-2 rounded-full bg-yes" />
      </span>
      <span className="font-medium text-yes">Live</span>
      {updatedAt && <span>· updated {timeAgo(updatedAt)}</span>}
    </span>
  );
}
