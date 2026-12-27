import { Link } from "react-router-dom";
import { ArrowDownRight, ArrowUpRight, Clock, Flame } from "lucide-react";
import type { Market } from "../lib/types";
import { compact, leadingOutcome, pct, plural, timeUntil } from "../lib/format";
import { outcomeColor } from "./ProbabilityBar";

/** Coloured 24h change in percentage points with an up/down arrow. */
export function ChangeBadge({ value, className = "" }: { value: number; className?: string }) {
  const up = value >= 0.05;
  const down = value <= -0.05;
  const Icon = down ? ArrowDownRight : ArrowUpRight;
  return (
    <span
      className={`num inline-flex items-center gap-0.5 font-medium ${up ? "text-yes" : down ? "text-no" : "text-muted"} ${className}`}
      title="24h change"
    >
      {(up || down) && <Icon className="h-3.5 w-3.5" aria-hidden />}
      {Math.abs(value).toFixed(1)}%
    </span>
  );
}

const levelColor = (p: number) =>
  p >= 0.5 ? "var(--color-yes)" : p >= 0.25 ? "var(--color-warn)" : "var(--color-no)";

const ARC = "M6 30 A24 24 0 0 1 54 30";

/** Small semicircle gauge coloured by level. */
function Gauge({ p }: { p: number }) {
  const v = Math.min(100, Math.max(0, p * 100));
  return (
    <div className="flex shrink-0 flex-col items-center" aria-label={`${pct(p)} chance`}>
      <div className="relative h-[34px] w-[60px]">
        <svg viewBox="0 0 60 34" className="h-full w-full" aria-hidden>
          <path d={ARC} fill="none" stroke="var(--color-surface-2)" strokeWidth={5} strokeLinecap="round" />
          <path
            d={ARC}
            fill="none"
            stroke={levelColor(p)}
            strokeWidth={5}
            strokeLinecap="round"
            pathLength={100}
            strokeDasharray={`${v} 100`}
            className="transition-[stroke-dasharray] duration-500"
          />
        </svg>
        <span className="num absolute inset-x-0 bottom-0 text-center text-sm font-bold leading-none">{pct(p)}</span>
      </div>
      <span className="mt-0.5 text-[10px] leading-none text-muted">chance</span>
    </div>
  );
}

function Chips({ m }: { m: Market }) {
  const resolvedLabel = m.resolvedOutcomeId
    ? m.outcomes.find((o) => o.id === m.resolvedOutcomeId)?.label
    : undefined;
  return (
    <div className="mb-1 flex flex-wrap items-center gap-1.5">
      <span className="rounded-full bg-surface-2 px-2 py-0.5 text-[10px] font-semibold uppercase tracking-wide text-muted">
        {m.category}
      </span>
      {m.trending && (
        <span className="inline-flex items-center gap-0.5 rounded-full bg-warn/15 px-1.5 py-0.5 text-[10px] font-semibold text-warn">
          <Flame className="h-3 w-3" aria-hidden />
          Trending
        </span>
      )}
      {m.status !== "open" && (
        <span className="rounded-full bg-no/15 px-2 py-0.5 text-[10px] font-semibold uppercase tracking-wide text-no">
          {m.status === "resolved" ? `Resolved${resolvedLabel ? `: ${resolvedLabel}` : ""}` : "Closed"}
        </span>
      )}
    </div>
  );
}

function FullCard({ market: m }: { market: Market }) {
  const href = `/market/${encodeURIComponent(m.id)}`;
  const binary = m.type === "binary";
  const yes = m.outcomes.find((o) => o.id === "yes");
  const no = m.outcomes.find((o) => o.id === "no");
  const top = m.outcomes
    .map((o, i) => ({ o, i }))
    .sort((a, b) => b.o.probability - a.o.probability)
    .slice(0, 3);

  return (
    <article className="card flex h-full flex-col gap-3 p-4 transition-colors hover:border-accent/40">
      <div className="flex items-start gap-3">
        <Link
          to={href}
          tabIndex={-1}
          aria-hidden
          className="grid h-10 w-10 shrink-0 place-items-center rounded-lg bg-surface-2 text-xl"
        >
          {m.icon}
        </Link>
        <div className="min-w-0 flex-1">
          <Chips m={m} />
          <Link
            to={href}
            className="line-clamp-2 text-[15px] font-semibold leading-snug text-ink decoration-muted/60 underline-offset-2 hover:underline"
          >
            {m.question}
          </Link>
        </div>
        {binary && yes && <Gauge p={yes.probability} />}
      </div>

      <div className="mt-auto">
        {binary ? (
          <div className="grid grid-cols-2 gap-2">
            <Link
              to={`${href}?outcome=yes`}
              className="num rounded-lg bg-yes/15 py-2 text-center text-sm font-semibold text-yes transition-colors hover:bg-yes hover:text-white"
            >
              {yes?.label ?? "Yes"} {pct(yes?.probability ?? 0)}
            </Link>
            <Link
              to={`${href}?outcome=no`}
              className="num rounded-lg bg-no/15 py-2 text-center text-sm font-semibold text-no transition-colors hover:bg-no hover:text-white"
            >
              {no?.label ?? "No"} {pct(no?.probability ?? 0)}
            </Link>
          </div>
        ) : (
          <ul className="space-y-1.5">
            {top.map(({ o, i }) => (
              <li key={o.id} className="flex items-center gap-2 text-sm">
                <span className="h-2 w-2 shrink-0 rounded-full" style={{ backgroundColor: outcomeColor(o, i) }} />
                <span className="min-w-0 flex-1 truncate text-ink/90">{o.label}</span>
                <span className="num font-semibold">{pct(o.probability)}</span>
                <Link
                  to={`${href}?outcome=${encodeURIComponent(o.id)}`}
                  className="rounded-md bg-accent/15 px-2 py-0.5 text-xs font-semibold text-accent transition-colors hover:bg-accent hover:text-white"
                >
                  Vote
                </Link>
              </li>
            ))}
            {m.outcomes.length > 3 && (
              <li>
                <Link to={href} className="text-xs text-muted hover:text-ink">
                  +{m.outcomes.length - 3} more
                </Link>
              </li>
            )}
          </ul>
        )}
      </div>

      <div className="flex items-center gap-2 border-t border-line/70 pt-3 text-xs text-muted">
        <span className="num">{compact(m.totalVotes)} {plural(m.totalVotes, "vote")}</span>
        <span aria-hidden>·</span>
        <ChangeBadge value={m.change24h} />
        <span className="ml-auto inline-flex items-center gap-1 whitespace-nowrap">
          <Clock className="h-3 w-3" aria-hidden />
          {timeUntil(m.endDate)}
        </span>
      </div>
    </article>
  );
}

/** Slim list-row variant (search results). */
function MarketRow({ market: m }: { market: Market }) {
  const lead = leadingOutcome(m);
  const binary = m.type === "binary";
  return (
    <Link
      to={`/market/${encodeURIComponent(m.id)}`}
      className="card group flex items-center gap-3 px-3 py-2.5 transition-colors hover:border-accent/40 hover:bg-surface-2/60"
    >
      <span className="grid h-9 w-9 shrink-0 place-items-center rounded-lg bg-surface-2 text-lg">{m.icon}</span>
      <div className="min-w-0 flex-1">
        <div className="truncate text-sm font-medium text-ink">{m.question}</div>
        <div className="mt-0.5 flex items-center gap-1.5 text-xs text-muted">
          <span className="truncate">{m.category}</span>
          {m.trending && <Flame className="h-3 w-3 shrink-0 text-warn" aria-label="Trending" />}
          <span aria-hidden>·</span>
          <span className="num whitespace-nowrap">{compact(m.totalVotes)} {plural(m.totalVotes, "vote")}</span>
          <span className="hidden whitespace-nowrap sm:inline">· {timeUntil(m.endDate)}</span>
        </div>
      </div>
      <div className="shrink-0 text-right">
        <div className="num text-base font-bold" style={binary && lead ? { color: levelColor(lead.probability) } : undefined}>
          {lead ? pct(lead.probability) : "—"}
        </div>
        <div className="max-w-[90px] truncate text-[11px] text-muted">{binary ? "chance" : lead?.label}</div>
      </div>
      <span className="hidden w-14 shrink-0 justify-end text-xs sm:flex">
        <ChangeBadge value={m.change24h} />
      </span>
    </Link>
  );
}

export default function MarketCard({ market, compact: slim = false }: { market: Market; compact?: boolean }) {
  return slim ? <MarketRow market={market} /> : <FullCard market={market} />;
}
