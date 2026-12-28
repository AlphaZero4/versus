import { useEffect, useRef, useState } from "react";
import { Link } from "react-router-dom";
import { Activity, Clock, Flame, Newspaper, RefreshCw, ServerCrash, Sparkles, TrendingUp, type LucideIcon } from "lucide-react";
import { api, type MarketSort } from "../lib/api";
import { compact, leadingOutcome, pct, plural, timeUntil } from "../lib/format";
import type { CategoryInfo, Market, NewsItem, LiveTopic } from "../lib/types";
import CategoryTabs from "../components/CategoryTabs";
import MarketCard, { ChangeBadge } from "../components/MarketCard";
import NewsCard from "../components/NewsCard";
import PriceChart from "../components/PriceChart";
import { outcomeColor } from "../components/ProbabilityBar";
import { PUBLIC_SITE } from "../lib/site";

const SORTS: { id: MarketSort; label: string; icon: LucideIcon }[] = [
  { id: "trending", label: "Trending", icon: Flame },
  { id: "volume", label: "Volume", icon: Activity },
  { id: "new", label: "New", icon: Sparkles },
  { id: "ending", label: "Ending soon", icon: Clock },
];

/** Keep the existing order on polls (no reorder flicker); new ids go to the end. */
function mergeStable(prev: Market[] | null, next: Market[]): Market[] {
  if (!prev) return next;
  const byId = new Map(next.map((m) => [m.id, m]));
  const kept = prev.filter((m) => byId.has(m.id)).map((m) => byId.get(m.id) as Market);
  const keptIds = new Set(kept.map((m) => m.id));
  return [...kept, ...next.filter((m) => !keptIds.has(m.id))];
}

const errMsg = (e: unknown) => (e instanceof Error ? e.message : String(e));

function Hero({ market: m }: { market: Market }) {
  const href = `/market/${encodeURIComponent(m.id)}`;
  const binary = m.type === "binary";
  const lead = leadingOutcome(m);
  const yes = m.outcomes.find((o) => o.id === "yes");
  const no = m.outcomes.find((o) => o.id === "no");
  const top = m.outcomes
    .map((o, i) => ({ o, i }))
    .sort((a, b) => b.o.probability - a.o.probability)
    .slice(0, 4);

  return (
    <section className="card relative overflow-hidden">
      <div className="pointer-events-none absolute -right-24 -top-24 h-72 w-72 rounded-full bg-accent/10 blur-3xl" />
      <div className="relative grid gap-6 p-5 md:grid-cols-[minmax(0,1fr)_minmax(0,1.25fr)] md:p-6">
        <div className="flex min-w-0 flex-col">
          <div className="mb-3 flex flex-wrap items-center gap-2 text-xs">
            <span className="inline-flex items-center gap-1 rounded-full bg-warn/15 px-2 py-0.5 font-semibold text-warn">
              <Flame className="h-3 w-3" aria-hidden />
              Featured
            </span>
            <span className="rounded-full bg-surface-2 px-2 py-0.5 text-muted">{m.category}</span>
          </div>
          <Link to={href} className="group flex items-start gap-3">
            <span className="grid h-12 w-12 shrink-0 place-items-center rounded-xl bg-surface-2 text-2xl">{m.icon}</span>
            <h1 className="text-xl font-bold leading-tight tracking-tight decoration-muted/60 underline-offset-4 group-hover:underline md:text-2xl">
              {m.question}
            </h1>
          </Link>

          <div className="mt-5 flex items-end gap-3">
            <span
              className="num text-5xl font-bold leading-none tracking-tight"
              style={binary ? undefined : { color: outcomeColor(lead, m.outcomes.indexOf(lead)) }}
            >
              {pct(lead.probability)}
            </span>
            <div className="text-sm leading-tight">
              <div className="max-w-[180px] truncate text-muted">{binary ? "chance" : lead.label}</div>
              <ChangeBadge value={m.change24h} />
            </div>
          </div>

          {binary ? (
            <div className="mt-5 grid grid-cols-2 gap-2">
              <Link
                to={`${href}?outcome=yes`}
                className="num rounded-lg bg-yes/15 py-2.5 text-center text-sm font-semibold text-yes transition-colors hover:bg-yes hover:text-white"
              >
                {yes?.label ?? "Yes"} {pct(yes?.probability ?? 0)}
              </Link>
              <Link
                to={`${href}?outcome=no`}
                className="num rounded-lg bg-no/15 py-2.5 text-center text-sm font-semibold text-no transition-colors hover:bg-no hover:text-white"
              >
                {no?.label ?? "No"} {pct(no?.probability ?? 0)}
              </Link>
            </div>
          ) : (
            <ul className="mt-5 space-y-1.5">
              {top.map(({ o, i }) => (
                <li key={o.id} className="flex items-center gap-2 text-sm">
                  <span className="h-2 w-2 shrink-0 rounded-full" style={{ backgroundColor: outcomeColor(o, i) }} />
                  <span className="min-w-0 flex-1 truncate">{o.label}</span>
                  <span className="num font-semibold">{pct(o.probability)}</span>
                  <Link
                    to={`${href}?outcome=${encodeURIComponent(o.id)}`}
                    className="rounded-md bg-accent/15 px-2 py-0.5 text-xs font-semibold text-accent transition-colors hover:bg-accent hover:text-white"
                  >
                    Vote
                  </Link>
                </li>
              ))}
            </ul>
          )}

          <div className="mt-auto flex flex-wrap items-center gap-x-2 gap-y-1 pt-5 text-xs text-muted">
            <span className="num">{compact(m.totalVotes)} {plural(m.totalVotes, "vote")}</span>
            <span aria-hidden>·</span>
            <span className="num">{compact(m.volume24h)} in 24h</span>
            <span aria-hidden>·</span>
            <span>{timeUntil(m.endDate)}</span>
          </div>
        </div>

        <div className="min-w-0 self-center">
          <PriceChart marketId={m.id} outcomes={m.outcomes} height={180} />
        </div>
      </div>
    </section>
  );
}

function HeroSkeleton() {
  return (
    <div className="card grid animate-pulse gap-6 p-5 md:grid-cols-[1fr_1.25fr] md:p-6">
      <div className="space-y-4">
        <div className="h-4 w-32 rounded bg-surface-2" />
        <div className="h-7 w-full rounded bg-surface-2" />
        <div className="h-7 w-2/3 rounded bg-surface-2" />
        <div className="h-12 w-28 rounded bg-surface-2" />
        <div className="h-10 w-full rounded bg-surface-2" />
      </div>
      <div className="h-[200px] rounded-lg bg-surface-2/70" />
    </div>
  );
}

function CardSkeleton() {
  return (
    <div className="card animate-pulse space-y-3 p-4">
      <div className="flex gap-3">
        <div className="h-10 w-10 rounded-lg bg-surface-2" />
        <div className="flex-1 space-y-2">
          <div className="h-3 w-16 rounded bg-surface-2" />
          <div className="h-4 w-full rounded bg-surface-2" />
          <div className="h-4 w-3/4 rounded bg-surface-2" />
        </div>
      </div>
      <div className="grid grid-cols-2 gap-2">
        <div className="h-9 rounded-lg bg-surface-2" />
        <div className="h-9 rounded-lg bg-surface-2" />
      </div>
      <div className="h-3 w-1/2 rounded bg-surface-2" />
    </div>
  );
}

function ApiError({ onRetry, message }: { onRetry: () => void; message?: string }) {
  return (
    <div className="card flex flex-col items-center gap-3 p-8 text-center">
      <ServerCrash className="h-8 w-8 text-no" aria-hidden />
      <div className="font-semibold">{PUBLIC_SITE ? "Versus could not be loaded" : "Can't reach the Versus API"}</div>
      <p hidden={PUBLIC_SITE} className="text-sm text-muted">
        Start it with{" "}
        <code className="rounded bg-surface-2 px-1.5 py-0.5 font-mono text-xs text-ink">
          cd backend &amp;&amp; go run ./cmd/server
        </code>
      </p>
      {message && <p className="text-xs text-muted/70">{message}</p>}
      <button
        type="button"
        onClick={onRetry}
        className="inline-flex items-center gap-1.5 rounded-lg bg-accent px-4 py-2 text-sm font-semibold text-white transition hover:brightness-110"
      >
        <RefreshCw className="h-4 w-4" aria-hidden />
        Retry
      </button>
    </div>
  );
}

export default function Home() {
  const [categories, setCategories] = useState<CategoryInfo[]>([]);
  const [category, setCategory] = useState("all");
  const [sort, setSort] = useState<MarketSort>("trending");
  const [markets, setMarkets] = useState<Market[] | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [reload, setReload] = useState(0);
  const [featured, setFeatured] = useState<Market | null>(null);
  const featuredId = useRef<string | null>(null);
  const [news, setNews] = useState<NewsItem[] | null>(null);
  const [trends, setTrends] = useState<Pick<LiveTopic, "title" | "traffic">[] | null>(null);
  const [trendsError, setTrendsError] = useState<string | null>(null);

  useEffect(() => {
    api.categories().then(setCategories).catch(() => {});
  }, [reload]);

  // Market grid: fresh load on filter change, stable merge on 5s polls.
  useEffect(() => {
    let alive = true;
    let initial = true;
    const params = { category: category === "all" ? undefined : category, sort, limit: 60 };
    const load = () => {
      api
        .markets(params)
        .then((list) => {
          if (!alive) return;
          const replace = initial;
          initial = false;
          setMarkets((prev) => (replace ? list : mergeStable(prev, list)));
          setError(null);
        })
        .catch((e: unknown) => {
          if (alive) setError(errMsg(e));
        })
        .finally(() => {
          if (alive) setLoading(false);
        });
    };
    setLoading(true);
    load();
    const t = window.setInterval(load, 5000);
    return () => {
      alive = false;
      window.clearInterval(t);
    };
  }, [category, sort, reload]);

  // Featured hero: pick the top trending market once, then keep polling that one.
  useEffect(() => {
    let alive = true;
    const load = async () => {
      try {
        const m = featuredId.current
          ? await api.market(featuredId.current)
          : (await api.markets({ sort: "trending", limit: 1 }))[0];
        if (!alive || !m) return;
        featuredId.current = m.id;
        setFeatured(m);
      } catch {
        featuredId.current = null;
      }
    };
    load();
    const t = window.setInterval(load, 5000);
    return () => {
      alive = false;
      window.clearInterval(t);
    };
  }, [reload]);

  // Right rail.
  useEffect(() => {
    let alive = true;
    const load = () => {
      if (!PUBLIC_SITE)
        api
          .news({ limit: 6 })
          .then((n) => {
            if (alive) setNews(n);
          })
          .catch(() => {
            if (alive) setNews((prev) => prev ?? []);
          });
      const topics = PUBLIC_SITE
        ? api.topRead("IN").then((t) => t.items.map((i) => ({ title: i.title, traffic: i.views })))
        : api.liveTrends("IN").then((t) => t.topics);
      topics
        .then((t) => {
          if (alive) setTrends(t.slice(0, 6));
        })
        .catch((e: unknown) => {
          if (!alive) return;
          setTrends((prev) => prev ?? []);
          setTrendsError(errMsg(e));
        });
    };
    load();
    const t = window.setInterval(load, 30_000);
    return () => {
      alive = false;
      window.clearInterval(t);
    };
  }, [reload]);

  const retry = () => {
    setError(null);
    setMarkets(null);
    setReload((r) => r + 1);
  };

  const fatal = !!error && !markets;

  return (
    <div className="grid gap-6 xl:grid-cols-[minmax(0,1fr)_320px]">
      <div className="min-w-0 space-y-5">
        {featured ? <Hero market={featured} /> : !fatal && <HeroSkeleton />}

        <div className="flex flex-col gap-3 md:flex-row md:items-center md:justify-between">
          <div className="min-w-0 flex-1">
            {categories.length > 0 ? (
              <CategoryTabs categories={categories} value={category} onChange={setCategory} />
            ) : (
              <div className="flex gap-1.5 overflow-hidden">
                {Array.from({ length: 6 }, (_, i) => (
                  <div key={i} className="h-8 w-20 shrink-0 animate-pulse rounded-full bg-surface" />
                ))}
              </div>
            )}
          </div>
          <div
            className="flex shrink-0 gap-0.5 self-start overflow-x-auto rounded-lg border border-line bg-surface p-0.5 [scrollbar-width:none] md:self-auto"
            role="tablist"
            aria-label="Sort markets"
          >
            {SORTS.map(({ id, label, icon: Icon }) => (
              <button
                key={id}
                type="button"
                role="tab"
                aria-selected={sort === id}
                onClick={() => setSort(id)}
                className={`inline-flex shrink-0 items-center gap-1.5 whitespace-nowrap rounded-md px-2.5 py-1.5 text-xs font-semibold transition-colors ${
                  sort === id ? "bg-surface-2 text-ink" : "text-muted hover:text-ink"
                }`}
              >
                <Icon className="h-3.5 w-3.5" aria-hidden />
                {label}
              </button>
            ))}
          </div>
        </div>

        {fatal ? (
          <ApiError onRetry={retry} message={error ?? undefined} />
        ) : !markets ? (
          <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
            {Array.from({ length: 9 }, (_, i) => (
              <CardSkeleton key={i} />
            ))}
          </div>
        ) : markets.length === 0 ? (
          <div className="card p-8 text-center text-sm text-muted">No markets in this category yet.</div>
        ) : (
          <div
            className={`grid gap-4 transition-opacity sm:grid-cols-2 lg:grid-cols-3 ${loading ? "opacity-60" : ""}`}
            aria-busy={loading}
          >
            {markets.map((m) => (
              <MarketCard key={m.id} market={m} />
            ))}
          </div>
        )}
        {error && markets && (
          <p className="text-xs text-warn">Live updates paused — can't reach the API, retrying…</p>
        )}
      </div>

      <aside className="min-w-0 space-y-4">
        <section hidden={PUBLIC_SITE} className="card p-4">
          <h2 className="mb-3 flex items-center gap-2 text-sm font-semibold">
            <Newspaper className="h-4 w-4 text-accent" aria-hidden />
            Breaking news
          </h2>
          {news === null ? (
            <div className="space-y-2">
              {Array.from({ length: 4 }, (_, i) => (
                <div key={i} className="h-14 animate-pulse rounded-lg bg-surface-2/70" />
              ))}
            </div>
          ) : news.length === 0 ? (
            <p className="text-xs text-muted">No news yet.</p>
          ) : (
            <div className="space-y-2">
              {news.map((n) => (
                <NewsCard key={n.id} item={n} compact />
              ))}
            </div>
          )}
        </section>

        <section className="card p-4">
          <h2 className="mb-2 flex items-center gap-2 text-sm font-semibold">
            <TrendingUp className="h-4 w-4 text-accent" aria-hidden />
            {PUBLIC_SITE ? "Most read in India" : "Trending searches in India"}
            <Link to="/trends" className="ml-auto text-xs font-normal text-accent hover:underline">
              All places
            </Link>
          </h2>
          {trends === null ? (
            <div className="space-y-2">
              {Array.from({ length: 6 }, (_, i) => (
                <div key={i} className="h-7 animate-pulse rounded bg-surface-2/70" />
              ))}
            </div>
          ) : trends.length === 0 ? (
            <p className="text-xs text-muted">{trendsError ?? "Nothing is trending right now."}</p>
          ) : (
            <ol className="-mx-2 space-y-0.5">
              {trends.map((t, i) => (
                <li key={t.title}>
                  <Link
                    to={`/trends?q=${encodeURIComponent(t.title)}`}
                    className="flex items-center gap-3 rounded-lg px-2 py-1.5 text-sm transition-colors hover:bg-surface-2"
                  >
                    <span className="num w-4 text-xs text-muted">{i + 1}</span>
                    <span className="min-w-0 flex-1 truncate">{t.title}</span>
                    <span className="num shrink-0 text-xs text-muted">{compact(t.traffic)}{!PUBLIC_SITE && "+"}</span>
                  </Link>
                </li>
              ))}
            </ol>
          )}
        </section>
      </aside>
    </div>
  );
}
