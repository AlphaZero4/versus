import { useEffect, useRef, useState, type ReactNode } from "react";
import { Link, useSearchParams } from "react-router-dom";
import { ChevronRight, Flame, Loader2, Search as SearchIcon, SearchX, X } from "lucide-react";
import { api } from "../lib/api";
import type { Market, SearchResults, Trend } from "../lib/types";
import MarketCard from "../components/MarketCard";
import NewsCard from "../components/NewsCard";
import { PUBLIC_SITE } from "../lib/site";
import TrendCard from "../components/TrendCard";

type Tab = "all" | "markets" | "news" | "trends";

const errMsg = (e: unknown) => (e instanceof Error ? e.message : String(e));

export default function Search() {
  const [params, setParams] = useSearchParams();
  const q = params.get("q") ?? "";
  const query = q.trim();

  const [input, setInput] = useState(q);
  const pushed = useRef(q);
  const [tab, setTab] = useState<Tab>("all");

  const [results, setResults] = useState<SearchResults | null>(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const [trends, setTrends] = useState<Trend[]>([]);
  const [popular, setPopular] = useState<Market[]>([]);

  // URL -> input (navbar search, chips, back/forward)
  useEffect(() => {
    if (q !== pushed.current) {
      pushed.current = q;
      setInput(q);
    }
  }, [q]);

  // input -> URL, debounced
  useEffect(() => {
    if (input === pushed.current) return;
    const t = window.setTimeout(() => {
      pushed.current = input;
      setParams(
        (prev) => {
          const next = new URLSearchParams(prev);
          if (input.trim()) next.set("q", input);
          else next.delete("q");
          return next;
        },
        { replace: true },
      );
    }, 250);
    return () => window.clearTimeout(t);
  }, [input, setParams]);

  // search
  useEffect(() => {
    if (!query) {
      setResults(null);
      setError(null);
      setLoading(false);
      return;
    }
    let cancelled = false;
    setLoading(true);
    setError(null);
    api
      .search(query)
      .then((r) => {
        if (!cancelled) setResults(r);
      })
      .catch((e: unknown) => {
        if (!cancelled) setError(errMsg(e));
      })
      .finally(() => {
        if (!cancelled) setLoading(false);
      });
    return () => {
      cancelled = true;
    };
  }, [query]);

  // discovery content for the empty state / no-results suggestions
  useEffect(() => {
    let cancelled = false;
    api
      .trends()
      .then((t) => {
        if (!cancelled) setTrends([...t].sort((a, b) => b.score - a.score));
      })
      .catch(() => {});
    api
      .markets({ sort: "trending", limit: 6 })
      .then((m) => {
        if (!cancelled) setPopular(m);
      })
      .catch(() => {});
    return () => {
      cancelled = true;
    };
  }, []);

  const markets = results?.markets ?? [];
  const news = results?.news ?? [];
  const trendHits = results?.trends ?? [];
  const total = markets.length + news.length + trendHits.length;

  const allTabs: { id: Tab; label: string; count: number }[] = [
    { id: "all", label: "All", count: total },
    { id: "markets", label: "Markets", count: markets.length },
    { id: "news", label: "News", count: news.length },
    { id: "trends", label: "Trends", count: trendHits.length },
  ];
  const tabs = allTabs.filter(
    (t) => (t.id !== "trends" || t.count > 0) && (t.id !== "news" || !PUBLIC_SITE), // sample topics exist in demo mode only
  );

  const trendChips = (
    <div className="flex flex-wrap gap-2">
      {trends.slice(0, 14).map((t) => (
        <Link
          key={t.id}
          to={`/search?q=${encodeURIComponent(t.keyword)}`}
          className="inline-flex items-center gap-1.5 rounded-full border border-line bg-surface px-3 py-1.5 text-sm text-ink/90 transition-colors hover:border-accent/60 hover:text-accent"
        >
          {t.score >= 75 && <Flame size={13} className="text-warn" aria-hidden="true" />}
          {t.keyword}
          <span className={`num text-xs ${t.change24h >= 0 ? "text-yes" : "text-no"}`}>
            {t.change24h >= 0 ? "▲" : "▼"}
            {Math.abs(t.change24h).toFixed(0)}%
          </span>
        </Link>
      ))}
    </div>
  );

  return (
    <div className="mx-auto flex w-full max-w-6xl min-w-0 flex-col gap-6">
      {/* search box */}
      <div className="relative">
        <SearchIcon
          size={20}
          className="pointer-events-none absolute left-4 top-1/2 -translate-y-1/2 text-muted"
          aria-hidden="true"
        />
        <input
          type="search"
          value={input}
          onChange={(e) => setInput(e.target.value)}
          placeholder={PUBLIC_SITE ? "Search markets…" : "Search markets and news…"}
          aria-label="Search"
          autoFocus
          className="h-14 w-full rounded-2xl border border-line bg-surface pl-12 pr-12 text-lg text-ink outline-none transition-colors placeholder:text-muted/70 focus:border-accent/70 focus:ring-4 focus:ring-accent/15 [&::-webkit-search-cancel-button]:hidden"
        />
        <div className="absolute right-3 top-1/2 flex -translate-y-1/2 items-center gap-1">
          {loading && <Loader2 size={18} className="animate-spin text-muted" aria-label="Searching" />}
          {input && (
            <button
              type="button"
              onClick={() => setInput("")}
              className="rounded-lg p-1.5 text-muted hover:bg-surface-2 hover:text-ink"
              aria-label="Clear search"
            >
              <X size={18} />
            </button>
          )}
        </div>
      </div>

      {!query ? (
        /* ---------- empty query: discovery ---------- */
        <>
          {trends.length > 0 && (
            <section className="flex flex-col gap-3">
              <h2 className="flex items-center gap-2 text-sm font-semibold uppercase tracking-wider text-muted">
                <Flame size={15} className="text-warn" /> Popular topics
              </h2>
              {trendChips}
            </section>
          )}
          <section className="flex flex-col gap-3">
            <SectionHeader title="Popular markets" action={<HeaderLink to="/">All markets</HeaderLink>} />
            {popular.length > 0 ? (
              <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
                {popular.map((m) => (
                  <MarketCard key={m.id} market={m} />
                ))}
              </div>
            ) : (
              <GridSkeleton />
            )}
          </section>
        </>
      ) : error ? (
        <div className="card flex flex-col items-center gap-2 p-10 text-center">
          <p className="font-semibold">Search failed</p>
          <p className="text-sm text-muted">{error}</p>
        </div>
      ) : !results ? (
        <GridSkeleton />
      ) : total === 0 ? (
        /* ---------- no results ---------- */
        <div className="card flex flex-col items-center gap-4 px-6 py-12 text-center">
          <SearchX size={36} className="text-muted" aria-hidden="true" />
          <div>
            <p className="text-lg font-semibold">No results for “{query}”</p>
            <p className="mt-1 text-sm text-muted">Try a broader keyword or a ticker like BTC-USD.</p>
            <InterestLink query={query} />
          </div>
          {trends.length > 0 && <div className="flex justify-center">{trendChips}</div>}
        </div>
      ) : (
        /* ---------- results ---------- */
        <div className="flex min-w-0 flex-col gap-5">
          <InterestLink query={query} />
          <div className="-mx-1 overflow-x-auto px-1">
            <div role="tablist" className="flex min-w-max gap-1 border-b border-line">
              {tabs.map((t) => (
                <button
                  key={t.id}
                  role="tab"
                  type="button"
                  aria-selected={tab === t.id}
                  onClick={() => setTab(t.id)}
                  className={`-mb-px flex items-center gap-2 border-b-2 px-3 py-2.5 text-sm font-medium transition-colors ${
                    tab === t.id ? "border-accent text-ink" : "border-transparent text-muted hover:text-ink"
                  }`}
                >
                  {t.label}
                  <span
                    className={`num rounded-full px-1.5 py-0.5 text-[11px] ${
                      tab === t.id ? "bg-accent/20 text-accent" : "bg-surface-2 text-muted"
                    }`}
                  >
                    {t.count}
                  </span>
                </button>
              ))}
            </div>
          </div>

          {tab === "all" && (
            <div className="flex flex-col gap-8">
              {markets.length > 0 && (
                <section className="flex flex-col gap-3">
                  <SectionHeader
                    title="Markets"
                    count={markets.length}
                    action={markets.length > 6 ? <TabLink onClick={() => setTab("markets")} /> : undefined}
                  />
                  <MarketGrid markets={markets.slice(0, 6)} />
                </section>
              )}
              {trendHits.length > 0 && (
                <section className="flex flex-col gap-3">
                  <SectionHeader
                    title="Trends"
                    count={trendHits.length}
                    action={trendHits.length > 4 ? <TabLink onClick={() => setTab("trends")} /> : undefined}
                  />
                  <TrendGrid trends={trendHits.slice(0, 4)} />
                </section>
              )}
              {news.length > 0 && (
                <section className="flex flex-col gap-3">
                  <SectionHeader
                    title="News"
                    count={news.length}
                    action={news.length > 5 ? <TabLink onClick={() => setTab("news")} /> : undefined}
                  />
                  <div className="flex flex-col gap-3">
                    {news.slice(0, 5).map((n) => (
                      <NewsCard key={n.id} item={n} />
                    ))}
                  </div>
                </section>
              )}
            </div>
          )}

          {tab === "markets" &&
            (markets.length ? <MarketGrid markets={markets} /> : <EmptyTab what="markets" query={query} />)}
          {tab === "news" &&
            (news.length ? (
              <div className="flex flex-col gap-3">
                {news.map((n) => (
                  <NewsCard key={n.id} item={n} />
                ))}
              </div>
            ) : (
              <EmptyTab what="news" query={query} />
            ))}
          {tab === "trends" &&
            (trendHits.length ? <TrendGrid trends={trendHits} /> : <EmptyTab what="trends" query={query} />)}
        </div>
      )}
    </div>
  );
}

function MarketGrid({ markets }: { markets: Market[] }) {
  return (
    <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
      {markets.map((m) => (
        <MarketCard key={m.id} market={m} />
      ))}
    </div>
  );
}

function TrendGrid({ trends }: { trends: Trend[] }) {
  return (
    <div className="grid grid-cols-1 gap-3 min-[420px]:grid-cols-2 lg:grid-cols-4">
      {trends.map((t) => (
        <TrendCard key={t.id} trend={t} />
      ))}
    </div>
  );
}

function SectionHeader({ title, count, action }: { title: string; count?: number; action?: ReactNode }) {
  return (
    <div className="flex items-center justify-between gap-3">
      <h2 className="flex items-center gap-2 text-base font-semibold">
        {title}
        {count !== undefined && <span className="num text-sm font-normal text-muted">{count}</span>}
      </h2>
      {action}
    </div>
  );
}

function HeaderLink({ to, children }: { to: string; children: ReactNode }) {
  return (
    <Link to={to} className="inline-flex items-center gap-0.5 text-sm text-accent hover:underline">
      {children}
      <ChevronRight size={15} />
    </Link>
  );
}

function TabLink({ onClick }: { onClick: () => void }) {
  return (
    <button type="button" onClick={onClick} className="inline-flex items-center gap-0.5 text-sm text-accent hover:underline">
      See all
      <ChevronRight size={15} />
    </button>
  );
}

function EmptyTab({ what, query }: { what: string; query: string }) {
  return (
    <div className="card p-10 text-center text-sm text-muted">
      No {what} match “{query}”.
    </div>
  );
}

function InterestLink({ query }: { query: string }) {
  return (
    <Link to={`/trends?q=${encodeURIComponent(query)}`} className="text-sm text-accent hover:underline">
      See interest in “{query}” over time
    </Link>
  );
}

function GridSkeleton() {
  return (
    <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3" aria-hidden="true">
      {Array.from({ length: 6 }, (_, i) => (
        <div key={i} className="card h-40 animate-pulse bg-surface-2/50" />
      ))}
    </div>
  );
}
