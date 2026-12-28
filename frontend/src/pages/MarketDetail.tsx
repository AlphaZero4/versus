import { useEffect, useRef, useState } from "react";
import { Link, useParams, useSearchParams } from "react-router-dom";
import { ArrowLeft, Calendar, CircleCheck, Flame, Info, Newspaper, RefreshCw, SearchX, Users } from "lucide-react";
import { api } from "../lib/api";
import { compact, fmtDate, leadingOutcome, pct, plural, timeUntil } from "../lib/format";
import type { Market, NewsItem, VoteResponse } from "../lib/types";
import { ChangeBadge } from "../components/MarketCard";
import NewsCard from "../components/NewsCard";
import PriceChart from "../components/PriceChart";
import ProbabilityBar, { outcomeColor } from "../components/ProbabilityBar";
import VotePanel from "../components/VotePanel";
import { PUBLIC_SITE } from "../lib/site";

type Status = "loading" | "ok" | "notfound" | "error";

function DetailSkeleton() {
  return (
    <div className="animate-pulse space-y-6">
      <div className="flex gap-4">
        <div className="h-16 w-16 rounded-2xl bg-surface-2" />
        <div className="flex-1 space-y-3">
          <div className="h-4 w-24 rounded bg-surface-2" />
          <div className="h-8 w-3/4 rounded bg-surface-2" />
          <div className="h-4 w-1/2 rounded bg-surface-2" />
        </div>
      </div>
      <div className="grid gap-6 lg:grid-cols-[minmax(0,1fr)_360px]">
        <div className="card h-[380px]" />
        <div className="card h-[420px]" />
      </div>
    </div>
  );
}

export default function MarketDetail() {
  const { id = "" } = useParams<{ id: string }>();
  const [params] = useSearchParams();
  const urlOutcome = params.get("outcome") ?? undefined;

  const [market, setMarket] = useState<Market | null>(null);
  const [status, setStatus] = useState<Status>("loading");
  const [stale, setStale] = useState(false);
  const [errText, setErrText] = useState("");
  const [reload, setReload] = useState(0);
  const [news, setNews] = useState<NewsItem[] | null>(null);
  const [selected, setSelected] = useState<string | undefined>(urlOutcome);
  const [refreshKey, setRefreshKey] = useState(0);
  const panelRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (urlOutcome) setSelected(urlOutcome);
  }, [urlOutcome]);

  // Market, polled every 5s.
  useEffect(() => {
    let alive = true;
    let timer = 0;
    setMarket(null);
    setStatus("loading");
    setStale(false);
    const load = () => {
      api
        .market(id)
        .then((m) => {
          if (!alive) return;
          setMarket(m);
          setStatus("ok");
          setStale(false);
        })
        .catch((e: unknown) => {
          if (!alive) return;
          const msg = e instanceof Error ? e.message : String(e);
          if (/not.?found|404/i.test(msg)) {
            setStatus("notfound");
            window.clearInterval(timer);
            return;
          }
          setErrText(msg);
          setStale(true);
          setStatus((s) => (s === "ok" ? s : "error"));
        });
    };
    load();
    timer = window.setInterval(load, 5000);
    return () => {
      alive = false;
      window.clearInterval(timer);
    };
  }, [id, reload]);

  // Related news.
  useEffect(() => {
    if (PUBLIC_SITE) return;
    let alive = true;
    setNews(null);
    api
      .marketNews(id)
      .then((n) => {
        if (alive) setNews(n);
      })
      .catch(() => {
        if (alive) setNews([]);
      });
    return () => {
      alive = false;
    };
  }, [id, reload]);

  const question = market?.question;
  useEffect(() => {
    if (!question) return;
    const prev = document.title;
    document.title = `${question} · Versus`;
    return () => {
      document.title = prev;
    };
  }, [question]);

  /** Select an outcome in the VotePanel (re-fires even if it was the last preselection). */
  const pick = (oid: string) => {
    setSelected(undefined);
    window.setTimeout(() => setSelected(oid), 0);
    if (window.matchMedia("(max-width: 1023px)").matches) {
      panelRef.current?.scrollIntoView({ behavior: "smooth", block: "start" });
    }
  };

  const onVoted = (r: VoteResponse) => {
    setMarket(r.market);
    setRefreshKey((k) => k + 1);
  };

  if (status === "notfound") {
    return (
      <div className="card mx-auto max-w-md p-8 text-center">
        <SearchX className="mx-auto h-8 w-8 text-muted" aria-hidden />
        <h1 className="mt-3 text-xl font-semibold">Market not found</h1>
        <p className="mt-1 text-sm text-muted">It may have been removed, or the link is wrong.</p>
        <Link to="/" className="mt-4 inline-block text-sm font-semibold text-accent hover:underline">
          Back to markets
        </Link>
      </div>
    );
  }

  if (!market) {
    if (status === "error") {
      return (
        <div className="card mx-auto max-w-lg p-8 text-center">
          <h1 className="text-lg font-semibold">Can't load this market</h1>
          <p hidden={PUBLIC_SITE} className="mt-1 text-sm text-muted">
            Can't reach the Versus API — start it with{" "}
            <code className="rounded bg-surface-2 px-1.5 py-0.5 font-mono text-xs text-ink">
              cd backend &amp;&amp; go run ./cmd/server
            </code>
          </p>
          {errText && <p className="mt-2 text-xs text-muted/70">{errText}</p>}
          <button
            type="button"
            onClick={() => setReload((r) => r + 1)}
            className="mt-4 inline-flex items-center gap-1.5 rounded-lg bg-accent px-4 py-2 text-sm font-semibold text-white transition hover:brightness-110"
          >
            <RefreshCw className="h-4 w-4" aria-hidden />
            Retry
          </button>
        </div>
      );
    }
    return <DetailSkeleton />;
  }

  const m = market;
  const binary = m.type === "binary";
  const lead = leadingOutcome(m);
  const leadIdx = m.outcomes.indexOf(lead);
  const open = m.status === "open";
  const rows = m.outcomes
    .map((o, i) => ({ o, i }))
    .sort((a, b) => (binary ? 0 : b.o.probability - a.o.probability));

  return (
    <div className="space-y-6">
      <div className="flex items-center justify-between gap-3">
        <Link to="/" className="inline-flex items-center gap-1 text-sm text-muted transition-colors hover:text-ink">
          <ArrowLeft className="h-4 w-4" aria-hidden />
          Markets
        </Link>
        {stale && <span className="text-xs text-warn">Reconnecting to the API…</span>}
      </div>

      <header className="flex items-start gap-4">
        <span className="grid h-14 w-14 shrink-0 place-items-center rounded-2xl bg-surface-2 text-3xl md:h-16 md:w-16">
          {m.icon}
        </span>
        <div className="min-w-0 flex-1">
          <div className="mb-1.5 flex flex-wrap items-center gap-1.5 text-xs">
            <span className="rounded-full bg-surface-2 px-2 py-0.5 font-medium text-muted">{m.category}</span>
            {m.trending && (
              <span className="inline-flex items-center gap-0.5 rounded-full bg-warn/15 px-2 py-0.5 font-semibold text-warn">
                <Flame className="h-3 w-3" aria-hidden />
                Trending
              </span>
            )}
            {!open && (
              <span className="rounded-full bg-no/15 px-2 py-0.5 font-semibold capitalize text-no">{m.status}</span>
            )}
          </div>
          <h1 className="text-xl font-bold leading-tight tracking-tight md:text-3xl">{m.question}</h1>
          <div className="mt-2 flex flex-wrap items-center gap-x-4 gap-y-1.5 text-sm text-muted">
            <span className="inline-flex items-center gap-1.5">
              <Users className="h-4 w-4" aria-hidden />
              <span className="num text-ink">{compact(m.totalVotes)}</span> {plural(m.totalVotes, "vote")}
            </span>
            <span className="inline-flex items-center gap-1.5">
              <Calendar className="h-4 w-4" aria-hidden />
              Ends {fmtDate(m.endDate)}
              {timeUntil(m.endDate) !== fmtDate(m.endDate) && (
                <span className="text-muted/70">({timeUntil(m.endDate)})</span>
              )}
            </span>
            <span className="inline-flex items-center gap-1">
              24h <ChangeBadge value={m.change24h} />
            </span>
          </div>
          {m.tickers.length > 0 && (
            <div className="mt-3 flex flex-wrap gap-1.5">
              {m.tickers.map((t) => (
                <Link
                  key={t}
                  to={`/signals?ticker=${encodeURIComponent(t)}`}
                  className="rounded-md border border-line bg-surface px-2 py-0.5 font-mono text-xs text-ink/90 transition-colors hover:border-accent/50 hover:text-accent"
                  title={`Signals for ${t}`}
                >
                  {t}
                </Link>
              ))}
            </div>
          )}
        </div>
      </header>

      <div className="grid gap-6 lg:grid-cols-[minmax(0,1fr)_360px]">
        {/* Chart */}
        <section className="card min-w-0 p-4 md:p-5 lg:col-start-1 lg:row-start-1">
          <div className="mb-4 flex flex-wrap items-end gap-x-3 gap-y-1">
            <span
              className="num text-4xl font-bold leading-none tracking-tight"
              style={binary ? undefined : { color: outcomeColor(lead, leadIdx) }}
            >
              {pct(lead.probability)}
            </span>
            <span className="max-w-[220px] truncate text-sm text-muted">{binary ? "chance" : lead.label}</span>
            <span className="text-sm">
              <ChangeBadge value={m.change24h} /> <span className="text-xs text-muted">past 24h</span>
            </span>
          </div>
          <PriceChart marketId={m.id} outcomes={m.outcomes} height={300} refreshKey={refreshKey} />
        </section>

        {/* Vote panel: right column on lg, right after the chart on mobile */}
        <aside className="lg:col-start-2 lg:row-span-2 lg:row-start-1">
          <div ref={panelRef} className="scroll-mt-28 lg:sticky lg:top-20">
            <VotePanel key={m.id} market={m} initialOutcomeId={selected} onVoted={onVoted} />
          </div>
        </aside>

        <div className="min-w-0 space-y-6 lg:col-start-1 lg:row-start-2">
          {/* Outcomes */}
          <section className="card overflow-hidden">
            <div className="flex items-center justify-between border-b border-line px-4 py-3">
              <h2 className="text-sm font-semibold">Outcomes</h2>
              <span className="text-xs text-muted">{m.outcomes.length} options</span>
            </div>
            <div className="px-4 py-3">
              <ProbabilityBar outcomes={m.outcomes} />
            </div>
            <table className="w-full text-sm">
              <thead>
                <tr className="border-y border-line text-left text-xs uppercase tracking-wide text-muted">
                  <th className="px-4 py-2 font-medium">Outcome</th>
                  <th className="px-2 py-2 text-right font-medium">Chance</th>
                  <th className="hidden px-2 py-2 text-right font-medium sm:table-cell">Votes</th>
                  <th className="px-4 py-2">
                    <span className="sr-only">Action</span>
                  </th>
                </tr>
              </thead>
              <tbody>
                {rows.map(({ o, i }) => {
                  const active = selected === o.id;
                  const won = m.resolvedOutcomeId === o.id;
                  return (
                    <tr
                      key={o.id}
                      className={`border-b border-line/60 transition-colors last:border-0 ${
                        active ? "bg-accent/5" : "hover:bg-surface-2/50"
                      }`}
                    >
                      <td className="px-4 py-3">
                        <div className="flex items-center gap-2.5">
                          <span
                            className="h-2.5 w-2.5 shrink-0 rounded-full"
                            style={{ backgroundColor: outcomeColor(o, i) }}
                          />
                          <span className="break-words font-medium">{o.label}</span>
                          {won && <CircleCheck className="h-4 w-4 shrink-0 text-yes" aria-label="Winning outcome" />}
                        </div>
                      </td>
                      <td className="num px-2 py-3 text-right font-semibold">{pct(o.probability, 1)}</td>
                      <td className="num hidden px-2 py-3 text-right text-muted sm:table-cell">{compact(o.votes)}</td>
                      <td className="px-4 py-3 text-right">
                        <button
                          type="button"
                          disabled={!open}
                          onClick={() => pick(o.id)}
                          className={`rounded-md px-3 py-1 text-xs font-semibold transition-colors disabled:cursor-not-allowed disabled:opacity-40 ${
                            binary
                              ? o.id === "yes"
                                ? "bg-yes/15 text-yes hover:bg-yes hover:text-white"
                                : "bg-no/15 text-no hover:bg-no hover:text-white"
                              : "bg-accent/15 text-accent hover:bg-accent hover:text-white"
                          }`}
                        >
                          Vote
                        </button>
                      </td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
          </section>

          {/* About */}
          <section className="card p-4 md:p-5">
            <h2 className="mb-2 flex items-center gap-2 text-sm font-semibold">
              <Info className="h-4 w-4 text-accent" aria-hidden />
              About this market
            </h2>
            <p className="whitespace-pre-line text-sm leading-relaxed text-ink/85">
              {m.description || "No description provided."}
            </p>
            <dl className="mt-4 grid grid-cols-2 gap-3 text-sm sm:grid-cols-4">
              <div>
                <dt className="text-xs text-muted">Created</dt>
                <dd className="num">{fmtDate(m.createdAt)}</dd>
              </div>
              <div>
                <dt className="text-xs text-muted">Ends</dt>
                <dd className="num">{fmtDate(m.endDate)}</dd>
              </div>
              <div>
                <dt className="text-xs text-muted">Votes (24h)</dt>
                <dd className="num">{compact(m.volume24h)}</dd>
              </div>
              <div>
                <dt className="text-xs text-muted">Status</dt>
                <dd className="capitalize">{m.status}</dd>
              </div>
            </dl>
            {m.tags.length > 0 && (
              <div className="mt-4 flex flex-wrap gap-1.5">
                {m.tags.map((t) => (
                  <Link
                    key={t}
                    to={`/search?q=${encodeURIComponent(t)}`}
                    className="rounded-full bg-surface-2 px-2.5 py-0.5 text-xs text-muted transition-colors hover:text-ink"
                  >
                    #{t}
                  </Link>
                ))}
              </div>
            )}
          </section>

          {/* Related news */}
          <section hidden={PUBLIC_SITE}>
            <h2 className="mb-3 flex items-center gap-2 text-sm font-semibold">
              <Newspaper className="h-4 w-4 text-accent" aria-hidden />
              Related news
            </h2>
            {news === null ? (
              <div className="grid gap-3 sm:grid-cols-2">
                {[0, 1].map((i) => (
                  <div key={i} className="card h-28 animate-pulse" />
                ))}
              </div>
            ) : news.length === 0 ? (
              <div className="card p-4 text-sm text-muted">No related news yet.</div>
            ) : (
              <div className="grid gap-3 sm:grid-cols-2">
                {news.map((n) => (
                  <NewsCard key={n.id} item={n} />
                ))}
              </div>
            )}
          </section>
        </div>
      </div>
    </div>
  );
}
