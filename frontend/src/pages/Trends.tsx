import { useEffect, useMemo, useState, type FormEvent } from "react";
import { useSearchParams } from "react-router-dom";
import { ArrowUpRight, Flame, MapPin, Search as SearchIcon, TrendingUp } from "lucide-react";
import { api } from "../lib/api";
import type { LiveTopic, LiveTrends, TopItem, TopRead, TrendLocation } from "../lib/types";
import { compact, timeAgo } from "../lib/format";
import InterestChart from "../components/InterestChart";
import { PUBLIC_SITE } from "../lib/site";

const POLL_MS = 60_000;
const DEFAULT_GEO = "IN";
const PAGE = 15;

/** What the chart shows. article + lang pin the exact Wikipedia page; without them the best match for q is used. */
type Topic = { q: string; article?: string; lang?: string };

const errMsg = (e: unknown) => (e instanceof Error ? e.message : String(e));

export default function Trends() {
  const [params, setParams] = useSearchParams();
  const geo = params.get("geo") || DEFAULT_GEO;
  const q = params.get("q") ?? "";
  const article = params.get("article") ?? undefined;
  const lang = params.get("lang") ?? undefined;

  const [locations, setLocations] = useState<TrendLocation[]>([]);
  const [live, setLive] = useState<LiveTrends | null>(null);
  const [liveError, setLiveError] = useState<string | null>(null);
  const [top, setTop] = useState<TopRead | null>(null);
  const [topError, setTopError] = useState<string | null>(null);
  const [sort, setSort] = useState<"volume" | "newest">("volume");
  const [topSort, setTopSort] = useState<"views" | "spikes">("views");
  const [showAll, setShowAll] = useState(false);
  const [input, setInput] = useState(q);
  const [auto, setAuto] = useState<Topic | null>(null); // charted until something is picked; fixed so polling can't swap it

  useEffect(() => setInput(q), [q]);

  useEffect(() => {
    let alive = true;
    api
      .trendLocations()
      // Wikipedia's lists are by country, and only countries have two-letter codes.
      .then((l) => alive && setLocations(PUBLIC_SITE ? l.filter((x) => x.code.length === 2) : l))
      .catch(() => {});
    return () => {
      alive = false;
    };
  }, []);

  useEffect(() => {
    if (PUBLIC_SITE) return setAuto(null); // Google does not let other websites read its list
    let alive = true;
    setLive(null);
    setLiveError(null);
    setShowAll(false);
    setAuto(null);
    const load = () =>
      api
        .liveTrends(geo)
        .then((l) => {
          if (!alive) return;
          setLive(l);
          setLiveError(null);
          const first = l.topics[0];
          if (first) setAuto((a) => a ?? { q: first.title });
        })
        .catch((e: unknown) => alive && setLiveError(errMsg(e)));
    load();
    const id = window.setInterval(load, POLL_MS);
    return () => {
      alive = false;
      window.clearInterval(id);
    };
  }, [geo]);

  useEffect(() => {
    let alive = true;
    setTop(null);
    setTopError(null);
    api
      .topRead(geo)
      .then((t) => alive && setTop(t))
      .catch((e: unknown) => alive && setTopError(errMsg(e)));
    return () => {
      alive = false;
    };
  }, [geo]);

  // Without live searches, chart the most-read topic instead.
  useEffect(() => {
    const first = top?.items[0];
    if ((liveError || PUBLIC_SITE) && first) setAuto((a) => a ?? { q: first.title, article: first.title, lang: first.lang });
  }, [liveError, top]);

  const show = (t: Topic, at = geo) => {
    const next = new URLSearchParams({ geo: at });
    for (const [k, v] of Object.entries(t)) if (v) next.set(k, v);
    setParams(next);
  };

  const topics = useMemo(() => {
    const list = [...(live?.topics ?? [])]; // the server sorts by volume
    if (sort === "newest") list.sort((a, b) => b.startedAt.localeCompare(a.startedAt));
    return list;
  }, [live, sort]);

  const read = useMemo(() => {
    const list = [...(top?.items ?? [])];
    if (topSort === "spikes") list.sort((a, b) => b.ratio - a.ratio);
    return list.slice(0, 20);
  }, [top, topSort]);

  const topic: Topic | null = q ? { q, article, lang } : auto;
  const groups = [...new Set(locations.map((l) => l.group))];
  const place = live?.location.name ?? locations.find((l) => l.code === geo)?.name ?? geo;
  const country = top ? (locations.find((l) => l.code === top.country)?.name ?? top.country) : "";

  const submit = (e: FormEvent) => {
    e.preventDefault();
    show({ q: input.trim() });
  };

  return (
    <div className="flex w-full min-w-0 flex-col gap-6">
      <header>
        <h1 className="text-2xl font-bold tracking-tight sm:text-3xl">Trends</h1>
        <p className="mt-1 text-sm text-muted">
          {PUBLIC_SITE ? "What people read on Wikipedia, by country." : "What people are searching for now, by country, state or US city."}
        </p>
      </header>

      <div className="card flex flex-col gap-2 p-3 sm:flex-row">
        <div className="relative sm:w-72">
          <MapPin size={16} className="pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 text-muted" aria-hidden="true" />
          <select
            value={geo}
            onChange={(e) => show({ q: "" }, e.target.value)}
            aria-label="Location"
            className="h-10 w-full appearance-none rounded-lg border border-line bg-bg pl-9 pr-8 text-sm outline-none focus:border-accent/70"
          >
            {locations.length === 0 && <option value={geo}>{place}</option>}
            {groups.map((g) => (
              <optgroup key={g} label={g}>
                {locations
                  .filter((l) => l.group === g)
                  .map((l) => (
                    <option key={l.code} value={l.code}>
                      {l.name}
                    </option>
                  ))}
              </optgroup>
            ))}
          </select>
          <span className="pointer-events-none absolute right-3 top-1/2 -translate-y-1/2 text-xs text-muted">▾</span>
        </div>
        <form onSubmit={submit} className="flex min-w-0 flex-1 gap-2">
          <div className="relative min-w-0 flex-1">
            <SearchIcon size={16} className="pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 text-muted" aria-hidden="true" />
            <input
              type="search"
              value={input}
              onChange={(e) => setInput(e.target.value)}
              maxLength={60}
              placeholder="Search any topic to see its spikes…"
              aria-label="Search a topic"
              className="h-10 w-full rounded-lg border border-line bg-bg pl-9 pr-3 text-sm outline-none placeholder:text-muted/70 focus:border-accent/70"
            />
          </div>
          <button type="submit" className="h-10 shrink-0 rounded-lg bg-accent px-4 text-sm font-semibold text-white hover:bg-accent/90">
            Search
          </button>
        </form>
      </div>

      {topic && <InterestChart key={`${topic.lang}/${topic.article}/${topic.q}`} query={topic.q} article={topic.article} lang={topic.lang} />}

      <div className={PUBLIC_SITE ? undefined : "grid min-w-0 gap-6 lg:grid-cols-[minmax(0,3fr)_minmax(0,2fr)]"}>
        <section className={PUBLIC_SITE ? "hidden" : "flex min-w-0 flex-col gap-3"}>
          <div className="flex flex-wrap items-center justify-between gap-2">
            <h2 className="flex items-center gap-2 text-lg font-semibold">
              <TrendingUp size={18} className="text-accent" aria-hidden="true" />
              Trending in {place}
            </h2>
            <Toggle
              label="Sort trending searches"
              value={sort}
              onChange={setSort}
              options={[
                ["volume", "Most searched"],
                ["newest", "Newest"],
              ]}
            />
          </div>
          {live && (
            <p className="text-xs text-muted">
              Google searches, last 24h · updated {timeAgo(live.updatedAt)}
              {live.stale && <span className="text-warn"> · refresh failed, showing older results</span>}
            </p>
          )}
          {!live && liveError ? (
            <Empty text={liveError} />
          ) : !live ? (
            <Loading />
          ) : topics.length === 0 ? (
            <Empty text={`Nothing is trending in ${place} right now.`} />
          ) : (
            <>
              <ol className="card divide-y divide-line">
                {(showAll ? topics : topics.slice(0, PAGE)).map((t, i) => (
                  <TopicRow key={t.title} topic={t} rank={i + 1} active={t.title === topic?.q} onPick={() => show({ q: t.title })} />
                ))}
              </ol>
              {topics.length > PAGE && !showAll && (
                <button type="button" onClick={() => setShowAll(true)} className="self-center text-sm text-accent hover:underline">
                  Show all {topics.length}
                </button>
              )}
            </>
          )}
        </section>

        <section className="flex min-w-0 flex-col gap-3">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <h2 className="text-lg font-semibold">Most read{country && ` in ${country}`}</h2>
            <Toggle
              label="Sort most-read topics"
              value={topSort}
              onChange={setTopSort}
              options={[
                ["views", "Most read"],
                ["spikes", "Biggest spikes"],
              ]}
            />
          </div>
          {top?.date && <p className="text-xs text-muted">Wikipedia views on {top.date} (UTC), compared with the day before</p>}
          {topError ? (
            <Empty text={topError} />
          ) : !top ? (
            <Loading />
          ) : read.length === 0 ? (
            <Empty text="Wikipedia doesn't publish this list for this country." />
          ) : (
            <ol className="card divide-y divide-line">
              {read.map((t) => (
                <li key={t.url} className="flex items-center gap-3 px-3 py-2 text-sm">
                  <button
                    type="button"
                    onClick={() => show({ q: t.title, article: t.title, lang: t.lang })}
                    className="min-w-0 flex-1 truncate text-left font-medium hover:text-accent"
                    title={t.title}
                  >
                    {t.title}
                  </button>
                  <Change item={t} />
                  <span className="num w-14 shrink-0 text-right text-muted">{compact(t.views)}</span>
                </li>
              ))}
            </ol>
          )}
        </section>
      </div>
    </div>
  );
}

function TopicRow({ topic: t, rank, active, onPick }: { topic: LiveTopic; rank: number; active: boolean; onPick: () => void }) {
  return (
    <li className={`flex gap-3 px-3 py-3 ${active ? "bg-surface-2/60" : ""}`}>
      <span className="num w-6 shrink-0 pt-0.5 text-right text-sm text-muted">{rank}</span>
      <div className="min-w-0 flex-1">
        <button
          type="button"
          onClick={onPick}
          aria-pressed={active}
          className="block max-w-full truncate text-left font-semibold hover:text-accent"
          title={`Show interest in ${t.title}`}
        >
          {t.title}
        </button>
        {t.news[0] && (
          <a
            href={t.news[0].url}
            target="_blank"
            rel="noopener noreferrer"
            className="mt-0.5 flex min-w-0 items-center gap-1 text-xs text-muted hover:text-ink"
          >
            <span className="truncate">
              {t.news[0].source && `${t.news[0].source}: `}
              {t.news[0].title}
            </span>
            <ArrowUpRight size={12} className="shrink-0" aria-hidden="true" />
          </a>
        )}
      </div>
      <div className="shrink-0 text-right">
        <div className="num flex items-center justify-end gap-1 text-sm font-semibold">
          {t.traffic > t.first && <Flame size={14} className="text-warn" aria-label="Rising" />}
          {compact(t.traffic)}+
        </div>
        <div className="text-xs text-muted">{timeAgo(t.startedAt)}</div>
      </div>
    </li>
  );
}

function Change({ item: { ratio, new: isNew } }: { item: TopItem }) {
  if (isNew)
    return (
      <span
        className="num shrink-0 rounded-md bg-accent/15 px-1.5 py-0.5 text-xs font-semibold text-accent"
        title="Not on the previous day's list, so it grew at least this much"
      >
        New {ratio >= 2 && `${ratio.toFixed(1)}×+`}
      </span>
    );
  if (ratio === 0) return null;
  if (ratio >= 2) return <span className="num shrink-0 rounded-md bg-yes/15 px-1.5 py-0.5 text-xs font-semibold text-yes">{ratio.toFixed(1)}×</span>;
  const p = Math.round((ratio - 1) * 100);
  return <span className="num shrink-0 text-xs text-muted">{p > 0 ? `+${p}` : p}%</span>;
}

function Toggle<T extends string>({ label, value, onChange, options }: { label: string; value: T; onChange: (v: T) => void; options: [T, string][] }) {
  return (
    <div className="flex shrink-0 gap-0.5 rounded-lg bg-surface-2 p-0.5" role="group" aria-label={label}>
      {options.map(([id, text]) => (
        <button
          key={id}
          type="button"
          aria-pressed={value === id}
          onClick={() => onChange(id)}
          className={`rounded-md px-2.5 py-1 text-xs font-semibold transition-colors ${value === id ? "bg-accent text-white" : "text-muted hover:text-ink"}`}
        >
          {text}
        </button>
      ))}
    </div>
  );
}

const Loading = () => <div className="card h-64 animate-pulse bg-surface-2/50" role="status" aria-label="Loading" />;
const Empty = ({ text }: { text: string }) => <div className="card p-8 text-center text-sm text-muted">{text}</div>;
