import { useEffect, useMemo, useRef, useState, type ReactNode } from "react";
import { Link, useSearchParams } from "react-router-dom";
import {
  Activity,
  ArrowDown,
  ArrowUp,
  Check,
  ChevronsUpDown,
  Copy,
  Download,
  Minus,
  TrendingDown,
  TrendingUp,
  X,
  Zap,
} from "lucide-react";
import { api } from "../lib/api";
import type { Signal, SignalDirection } from "../lib/types";
import { PUBLIC_SITE } from "../lib/site";
import { CATEGORIES, compact, pct, signed, timeAgo } from "../lib/format";

const POLL_MS = 10_000;

type DirFilter = "ALL" | SignalDirection;
type SortKey =
  | "market"
  | "outcome"
  | "probability"
  | "votes"
  | "change1h"
  | "change24h"
  | "voteVelocity"
  | "conviction"
  | "newsSentiment"
  | "score"
  | "direction";

const DIRS: { id: DirFilter; label: string }[] = [
  { id: "ALL", label: "All" },
  { id: "BULLISH", label: "Bullish" },
  { id: "BEARISH", label: "Bearish" },
  { id: "NEUTRAL", label: "Neutral" },
];

const errMsg = (e: unknown) => (e instanceof Error ? e.message : String(e));
const clamp = (v: number, lo: number, hi: number) => Math.min(hi, Math.max(lo, v));
const tone = (v: number, eps = 0) => (v > eps ? "text-yes" : v < -eps ? "text-no" : "text-muted");

function sortValue(s: Signal, key: SortKey): number | string {
  switch (key) {
    case "market":
      return s.question.toLowerCase();
    case "outcome":
      return s.outcomeLabel.toLowerCase();
    case "score":
      return Math.abs(s.score);
    case "direction":
      return s.score;
    default:
      return s[key];
  }
}

export default function Signals() {
  const [params, setParams] = useSearchParams();
  const ticker = (params.get("ticker") ?? "").trim();
  const category = params.get("category") ?? "";

  const [tickerInput, setTickerInput] = useState(ticker);
  const pushed = useRef(ticker);
  const [direction, setDirection] = useState<DirFilter>("ALL");
  const [sort, setSort] = useState<{ key: SortKey; desc: boolean }>({ key: "score", desc: true });

  const [signals, setSignals] = useState<Signal[] | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [updatedAt, setUpdatedAt] = useState<string | null>(null);
  const [copied, setCopied] = useState<"idle" | "ok" | "err">("idle");
  const [, setNow] = useState(0);

  const updateParam = (key: string, value: string) =>
    setParams(
      (prev) => {
        const next = new URLSearchParams(prev);
        if (value) next.set(key, value);
        else next.delete(key);
        return next;
      },
      { replace: true },
    );

  // URL -> ticker input (chips, back/forward, links from news cards)
  useEffect(() => {
    if (ticker !== pushed.current) {
      pushed.current = ticker;
      setTickerInput(ticker);
    }
  }, [ticker]);

  // ticker input -> URL, debounced
  useEffect(() => {
    const value = tickerInput.trim();
    if (value === pushed.current) return;
    const t = window.setTimeout(() => {
      pushed.current = value;
      updateParam("ticker", value);
    }, 300);
    return () => window.clearTimeout(t);
  }, [tickerInput]); // updateParam is stable in behaviour; re-running on its identity would reset the debounce

  const filters = useMemo(
    () => ({ category: category || undefined, ticker: ticker || undefined }),
    [category, ticker],
  );

  // fetch + auto-refresh
  useEffect(() => {
    let cancelled = false;
    const load = () =>
      api
        .signals(filters)
        .then((s) => {
          if (cancelled) return;
          setSignals(s);
          setError(null);
          setUpdatedAt(new Date().toISOString());
        })
        .catch((e: unknown) => {
          if (cancelled) return;
          setError(errMsg(e));
          setSignals((prev) => prev ?? []);
        });
    load();
    const id = window.setInterval(load, POLL_MS);
    return () => {
      cancelled = true;
      window.clearInterval(id);
    };
  }, [filters]);

  useEffect(() => {
    const id = window.setInterval(() => setNow((n) => n + 1), 5_000);
    return () => window.clearInterval(id);
  }, []);

  const all = signals ?? [];

  const summary = useMemo(() => {
    let bull = 0;
    let bear = 0;
    let neutral = 0;
    let absSum = 0;
    let strongest: Signal | null = null;
    for (const s of all) {
      if (s.direction === "BULLISH") bull++;
      else if (s.direction === "BEARISH") bear++;
      else neutral++;
      absSum += Math.abs(s.score);
      if (!strongest || Math.abs(s.score) > Math.abs(strongest.score)) strongest = s;
    }
    return { bull, bear, neutral, avgAbs: all.length ? absSum / all.length : 0, strongest };
  }, [all]);

  const rows = useMemo(() => {
    const filtered = direction === "ALL" ? all : all.filter((s) => s.direction === direction);
    const { key, desc } = sort;
    return [...filtered].sort((a, b) => {
      const va = sortValue(a, key);
      const vb = sortValue(b, key);
      const cmp = typeof va === "string" && typeof vb === "string" ? va.localeCompare(vb) : Number(va) - Number(vb);
      return desc ? -cmp : cmp;
    });
  }, [all, direction, sort]);

  const toggleSort = (key: SortKey) =>
    setSort((prev) =>
      prev.key === key ? { key, desc: !prev.desc } : { key, desc: key !== "market" && key !== "outcome" },
    );

  const copyJson = async () => {
    try {
      await navigator.clipboard.writeText(JSON.stringify(rows, null, 2));
      setCopied("ok");
    } catch {
      setCopied("err");
    }
    window.setTimeout(() => setCopied("idle"), 1600);
  };

  const exportCsv = async () => {
    try {
      const a = document.createElement("a");
      a.href = URL.createObjectURL(await api.signalsCsv(filters));
      a.download = `versus-signals-${new Date().toISOString().slice(0, 10)}.csv`;
      a.click();
      window.setTimeout(() => URL.revokeObjectURL(a.href), 10_000);
    } catch (e) {
      setError(errMsg(e));
    }
  };

  const strongest = summary.strongest;

  return (
    <div className="flex w-full min-w-0 flex-col gap-6">
      {/* header */}
      <header className="flex flex-col gap-3 sm:flex-row sm:items-end sm:justify-between">
        <div className="min-w-0">
          <div className="flex items-center gap-3">
            <h1 className="text-2xl font-bold tracking-tight sm:text-3xl">Signals</h1>
            <LiveDot error={error} />
          </div>
          <p className="mt-1 text-sm text-muted">
            Crowd conviction turned into trading signals — refreshed every {POLL_MS / 1000}s
            {updatedAt && <> · updated {timeAgo(updatedAt)}</>}
          </p>
        </div>
        <div className="flex shrink-0 gap-2">
          <button
            type="button"
            onClick={exportCsv}
            className="inline-flex h-9 items-center gap-1.5 rounded-lg bg-accent px-3 text-sm font-semibold text-white transition-colors hover:bg-accent/85"
          >
            <Download size={15} aria-hidden="true" /> Export CSV
          </button>
          <button
            type="button"
            onClick={copyJson}
            disabled={rows.length === 0}
            className="inline-flex h-9 items-center gap-1.5 rounded-lg border border-line bg-surface px-3 text-sm font-medium text-ink transition-colors hover:bg-surface-2 disabled:opacity-50"
          >
            {copied === "ok" ? (
              <Check size={15} className="text-yes" aria-hidden="true" />
            ) : (
              <Copy size={15} aria-hidden="true" />
            )}
            {copied === "ok" ? "Copied" : copied === "err" ? "Copy failed" : "Copy JSON"}
          </button>
        </div>
      </header>

      {/* summary tiles */}
      <div className="grid grid-cols-2 gap-3 sm:grid-cols-3 lg:grid-cols-5">
        <Tile
          label="Bullish"
          value={signals ? String(summary.bull) : "—"}
          icon={<TrendingUp size={15} />}
          accent="text-yes"
          active={direction === "BULLISH"}
          onClick={() => setDirection((d) => (d === "BULLISH" ? "ALL" : "BULLISH"))}
        />
        <Tile
          label="Bearish"
          value={signals ? String(summary.bear) : "—"}
          icon={<TrendingDown size={15} />}
          accent="text-no"
          active={direction === "BEARISH"}
          onClick={() => setDirection((d) => (d === "BEARISH" ? "ALL" : "BEARISH"))}
        />
        <Tile
          label="Neutral"
          value={signals ? String(summary.neutral) : "—"}
          icon={<Minus size={15} />}
          accent="text-muted"
          active={direction === "NEUTRAL"}
          onClick={() => setDirection((d) => (d === "NEUTRAL" ? "ALL" : "NEUTRAL"))}
        />
        <Tile
          label="Avg |score|"
          value={signals && all.length ? summary.avgAbs.toFixed(1) : "—"}
          icon={<Activity size={15} />}
          accent="text-accent"
        />
        <div className="card col-span-2 flex min-w-0 flex-col justify-between gap-1 p-3 sm:col-span-1">
          <div className="flex items-center gap-1.5 text-[11px] font-medium uppercase tracking-wider text-muted">
            <Zap size={14} className="text-warn" aria-hidden="true" /> Strongest signal
          </div>
          {strongest ? (
            <Link to={`/market/${encodeURIComponent(strongest.marketId)}`} className="group min-w-0">
              <div className="flex items-baseline gap-2">
                <span className={`num text-xl font-semibold ${tone(strongest.score)}`}>{signed(strongest.score, 0)}</span>
                <span className="truncate text-xs text-muted">{strongest.outcomeLabel}</span>
              </div>
              <div className="truncate text-xs text-ink/90 group-hover:text-accent">{strongest.question}</div>
            </Link>
          ) : (
            <div className="num text-xl font-semibold text-muted">—</div>
          )}
        </div>
      </div>

      {/* filters */}
      <div className="card flex flex-col gap-2 p-3 sm:flex-row sm:flex-wrap sm:items-center">
        <select
          value={category}
          onChange={(e) => updateParam("category", e.target.value)}
          aria-label="Category"
          className="h-9 rounded-lg border border-line bg-bg px-3 text-sm outline-none focus:border-accent/70 sm:w-44"
        >
          <option value="">All categories</option>
          {CATEGORIES.map((c) => (
            <option key={c} value={c}>
              {c}
            </option>
          ))}
        </select>
        <div className="relative sm:w-48">
          <input
            value={tickerInput}
            onChange={(e) => setTickerInput(e.target.value.toUpperCase())}
            placeholder="Ticker, e.g. BTC-USD"
            aria-label="Ticker"
            spellCheck={false}
            className="h-9 w-full rounded-lg border border-line bg-bg px-3 pr-8 font-mono text-sm uppercase outline-none placeholder:font-sans placeholder:normal-case placeholder:text-muted/70 focus:border-accent/70"
          />
          {tickerInput && (
            <button
              type="button"
              onClick={() => setTickerInput("")}
              className="absolute right-2 top-1/2 -translate-y-1/2 rounded p-0.5 text-muted hover:text-ink"
              aria-label="Clear ticker"
            >
              <X size={14} />
            </button>
          )}
        </div>
        <div className="flex overflow-x-auto rounded-lg border border-line bg-bg p-0.5 sm:ml-auto" role="group" aria-label="Direction">
          {DIRS.map((d) => (
            <button
              key={d.id}
              type="button"
              onClick={() => setDirection(d.id)}
              aria-pressed={direction === d.id}
              className={`flex-1 whitespace-nowrap rounded-md px-3 py-1.5 text-xs font-semibold transition-colors ${
                direction === d.id
                  ? d.id === "BULLISH"
                    ? "bg-yes/20 text-yes"
                    : d.id === "BEARISH"
                      ? "bg-no/20 text-no"
                      : "bg-surface-2 text-ink"
                  : "text-muted hover:text-ink"
              }`}
            >
              {d.label}
            </button>
          ))}
        </div>
      </div>

      {/* table */}
      <div className="card min-w-0 overflow-hidden">
        <div className="overflow-x-auto">
          <table className="w-full min-w-[1160px] border-collapse text-sm">
            <thead>
              <tr className="border-b border-line bg-surface-2 text-[11px] uppercase tracking-wider text-muted">
                <Th k="market" sort={sort} onSort={toggleSort} align="left" sticky>
                  Market
                </Th>
                <Th k="outcome" sort={sort} onSort={toggleSort} align="left">
                  Outcome
                </Th>
                <Th k="probability" sort={sort} onSort={toggleSort}>
                  Prob
                </Th>
                <Th k="votes" sort={sort} onSort={toggleSort}>
                  Votes
                </Th>
                <Th k="change1h" sort={sort} onSort={toggleSort}>
                  Δ1h
                </Th>
                <Th k="change24h" sort={sort} onSort={toggleSort}>
                  Δ24h
                </Th>
                <Th k="voteVelocity" sort={sort} onSort={toggleSort}>
                  Votes/h
                </Th>
                <Th k="conviction" sort={sort} onSort={toggleSort}>
                  Conviction
                </Th>
                {!PUBLIC_SITE && (
                  <Th k="newsSentiment" sort={sort} onSort={toggleSort}>
                    News
                  </Th>
                )}
                <Th k="score" sort={sort} onSort={toggleSort} align="center">
                  Score
                </Th>
                <Th k="direction" sort={sort} onSort={toggleSort} align="center">
                  Signal
                </Th>
                <th className="px-3 py-2.5 text-left font-medium">Tickers</th>
              </tr>
            </thead>
            <tbody>
              {signals === null ? (
                Array.from({ length: 8 }, (_, i) => (
                  <tr key={i} className="border-b border-line/60">
                    <td colSpan={12} className="px-3 py-3">
                      <div className="h-5 animate-pulse rounded bg-surface-2/70" />
                    </td>
                  </tr>
                ))
              ) : rows.length === 0 ? (
                <tr>
                  <td colSpan={12} className="px-3 py-12 text-center text-sm text-muted">
                    {error ? `Couldn't load signals: ${error}` : "No signals match these filters."}
                  </td>
                </tr>
              ) : (
                rows.map((s) => (
                  <tr
                    key={`${s.marketId}:${s.outcomeId}`}
                    className="group border-b border-line/60 last:border-0 hover:bg-surface-2"
                  >
                    <td className="sticky left-0 z-10 min-w-[220px] max-w-[300px] bg-surface px-3 py-2.5 group-hover:bg-surface-2">
                      <Link
                        to={`/market/${encodeURIComponent(s.marketId)}`}
                        className="line-clamp-2 font-medium leading-snug text-ink hover:text-accent"
                        title={s.question}
                      >
                        {s.question}
                      </Link>
                      <div className="mt-0.5 text-[11px] text-muted">{s.category}</div>
                    </td>
                    <td className="px-3 py-2.5">
                      <span className="whitespace-nowrap rounded-md bg-surface-2 px-1.5 py-0.5 text-xs font-medium">
                        {s.outcomeLabel}
                      </span>
                    </td>
                    <td className="num px-3 py-2.5 text-right font-semibold">{pct(s.probability, 1)}</td>
                    <td className="num px-3 py-2.5 text-right text-ink/90">{compact(s.votes)}</td>
                    <td className={`num px-3 py-2.5 text-right ${tone(s.change1h)}`}>{signed(s.change1h)}pp</td>
                    <td className={`num px-3 py-2.5 text-right ${tone(s.change24h)}`}>{signed(s.change24h)}pp</td>
                    <td className="num px-3 py-2.5 text-right text-ink/90">
                      {s.voteVelocity >= 1000 ? compact(s.voteVelocity) : s.voteVelocity.toFixed(1)}
                    </td>
                    <td className="px-3 py-2.5">
                      <div className="flex items-center justify-end gap-2">
                        <div className="h-1.5 w-12 overflow-hidden rounded-full bg-surface-2" aria-hidden="true">
                          <div
                            className="h-full rounded-full bg-accent"
                            style={{ width: `${clamp(s.conviction, 0, 100)}%` }}
                          />
                        </div>
                        <span className="num w-7 text-right text-ink/90">{Math.round(s.conviction)}</span>
                      </div>
                    </td>
                    {!PUBLIC_SITE && (
                      <td className={`num px-3 py-2.5 text-right ${tone(s.newsSentiment, 0.15)}`}>
                        {signed(s.newsSentiment, 2)}
                      </td>
                    )}
                    <td className="px-3 py-2.5">
                      <ScoreBar score={s.score} />
                    </td>
                    <td className="px-3 py-2.5 text-center">
                      <DirectionBadge direction={s.direction} />
                    </td>
                    <td className="px-3 py-2.5">
                      <div className="flex max-w-[180px] flex-wrap gap-1">
                        {s.tickers.length === 0 && <span className="text-xs text-muted">—</span>}
                        {s.tickers.map((t) => (
                          <button
                            key={t}
                            type="button"
                            onClick={() => setTickerInput(t)}
                            title={`Filter by ${t}`}
                            className={`rounded-md px-1.5 py-0.5 font-mono text-[11px] font-medium ring-1 ring-inset transition-colors ${
                              t === ticker
                                ? "bg-accent/20 text-accent ring-accent/40"
                                : "bg-surface-2 text-ink/80 ring-line hover:text-accent hover:ring-accent/50"
                            }`}
                          >
                            {t}
                          </button>
                        ))}
                      </div>
                    </td>
                  </tr>
                ))
              )}
            </tbody>
          </table>
        </div>
        {signals !== null && rows.length > 0 && (
          <div className="flex items-center justify-between border-t border-line px-3 py-2 text-xs text-muted">
            <span className="num">
              {rows.length} of {all.length} signals
            </span>
            <span className="hidden sm:inline">Click a column to sort · click a ticker to filter</span>
          </div>
        )}
      </div>

      <p className="text-xs text-muted">The score comes from vote momentum alone, and odds with few votes behind them say little. Not financial
        advice.</p>
    </div>
  );
}

function Th({
  k,
  sort,
  onSort,
  align = "right",
  sticky = false,
  children,
}: {
  k: SortKey;
  sort: { key: SortKey; desc: boolean };
  onSort: (k: SortKey) => void;
  align?: "left" | "right" | "center";
  sticky?: boolean;
  children: ReactNode;
}) {
  const active = sort.key === k;
  const Icon = active ? (sort.desc ? ArrowDown : ArrowUp) : ChevronsUpDown;
  const justify = align === "left" ? "justify-start" : align === "center" ? "justify-center" : "justify-end";
  return (
    <th
      scope="col"
      aria-sort={active ? (sort.desc ? "descending" : "ascending") : "none"}
      className={`px-3 py-2.5 font-medium ${sticky ? "sticky left-0 z-20 bg-surface-2" : ""}`}
    >
      <button
        type="button"
        onClick={() => onSort(k)}
        className={`inline-flex w-full items-center gap-1 whitespace-nowrap uppercase tracking-wider transition-colors hover:text-ink ${justify} ${
          active ? "text-ink" : ""
        }`}
      >
        {children}
        <Icon size={12} className={active ? "text-accent" : "opacity-50"} aria-hidden="true" />
      </button>
    </th>
  );
}

function ScoreBar({ score }: { score: number }) {
  const s = clamp(score, -100, 100);
  const width = `${Math.abs(s) / 2}%`;
  return (
    <div className="flex items-center justify-center gap-2" title={`Score ${signed(s, 1)}`}>
      <div className="relative h-2 w-28 overflow-hidden rounded-full bg-surface-2" aria-hidden="true">
        <div
          className={`absolute inset-y-0 ${s >= 0 ? "rounded-r-full bg-yes" : "rounded-l-full bg-no"}`}
          style={s >= 0 ? { left: "50%", width } : { right: "50%", width }}
        />
        <div className="absolute inset-y-0 left-1/2 w-px -translate-x-1/2 bg-muted/60" />
      </div>
      <span className={`num w-9 text-right text-xs font-semibold ${tone(s)}`}>{signed(s, 0)}</span>
    </div>
  );
}

function DirectionBadge({ direction }: { direction: SignalDirection }) {
  const cfg =
    direction === "BULLISH"
      ? { cls: "bg-yes/15 text-yes ring-yes/30", Icon: TrendingUp }
      : direction === "BEARISH"
        ? { cls: "bg-no/15 text-no ring-no/30", Icon: TrendingDown }
        : { cls: "bg-surface-2 text-muted ring-line", Icon: Minus };
  return (
    <span
      className={`inline-flex items-center gap-1 rounded-md px-2 py-0.5 text-[11px] font-bold tracking-wide ring-1 ring-inset ${cfg.cls}`}
    >
      <cfg.Icon size={12} strokeWidth={2.5} aria-hidden="true" />
      {direction}
    </span>
  );
}

function Tile({
  label,
  value,
  icon,
  accent,
  active = false,
  onClick,
}: {
  label: string;
  value: string;
  icon: ReactNode;
  accent: string;
  active?: boolean;
  onClick?: () => void;
}) {
  const inner = (
    <>
      <div className="flex items-center gap-1.5 text-[11px] font-medium uppercase tracking-wider text-muted">
        <span className={accent} aria-hidden="true">
          {icon}
        </span>
        {label}
      </div>
      <div className={`num mt-1 text-2xl font-semibold ${accent === "text-muted" ? "text-ink" : accent}`}>{value}</div>
    </>
  );
  const cls = `card min-w-0 p-3 text-left transition-colors ${active ? "border-accent/60 bg-accent/10" : ""}`;
  return onClick ? (
    <button type="button" onClick={onClick} aria-pressed={active} className={`${cls} hover:border-accent/50`}>
      {inner}
    </button>
  ) : (
    <div className={cls}>{inner}</div>
  );
}

function LiveDot({ error }: { error: string | null }) {
  if (error) {
    return (
      <span
        className="inline-flex items-center gap-1.5 rounded-full bg-warn/15 px-2 py-0.5 text-[11px] font-semibold text-warn"
        title={error}
      >
        <span className="h-1.5 w-1.5 rounded-full bg-warn" aria-hidden="true" /> Offline
      </span>
    );
  }
  return (
    <span className="inline-flex items-center gap-1.5 rounded-full bg-yes/10 px-2 py-0.5 text-[11px] font-semibold text-yes">
      <span className="relative flex h-2 w-2" aria-hidden="true">
        <span className="absolute inline-flex h-full w-full animate-ping rounded-full bg-yes opacity-75" />
        <span className="relative inline-flex h-2 w-2 rounded-full bg-yes" />
      </span>
      Live
    </span>
  );
}
