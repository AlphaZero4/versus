import { useEffect, useState } from "react";
import { Link } from "react-router-dom";
import { api } from "../lib/api";
import { leadingOutcome, pct } from "../lib/format";
import type { Market } from "../lib/types";
import { ChangeBadge } from "./MarketCard";

const short = (s: string, n: number) => (s.length > n ? `${s.slice(0, n - 1).trimEnd()}…` : s);

function TickerItem({ m, ghost = false }: { m: Market; ghost?: boolean }) {
  const lead = m.outcomes.length ? leadingOutcome(m) : undefined;
  return (
    <Link
      to={`/market/${encodeURIComponent(m.id)}`}
      tabIndex={ghost ? -1 : undefined}
      className="flex h-full shrink-0 items-center gap-2 border-r border-line/60 px-4 text-xs text-muted transition-colors hover:bg-surface-2/60 hover:text-ink"
    >
      <span className="text-sm leading-none">{m.icon}</span>
      <span className="whitespace-nowrap text-ink/85">{short(m.question, 44)}</span>
      {lead && (
        <span className="num whitespace-nowrap font-semibold text-ink">
          {short(lead.label, 16)} {pct(lead.probability)}
        </span>
      )}
      <ChangeBadge value={m.change24h} />
    </Link>
  );
}

/** Marquee of top movers, polled every 10s. */
export default function LiveTicker() {
  const [markets, setMarkets] = useState<Market[]>([]);

  useEffect(() => {
    let alive = true;
    const load = () => {
      api
        .markets({ sort: "trending", limit: 12 })
        .then((m) => {
          if (alive) setMarkets(m);
        })
        .catch(() => {});
    };
    load();
    const t = window.setInterval(load, 10_000);
    return () => {
      alive = false;
      window.clearInterval(t);
    };
  }, []);

  return (
    <div className="relative h-9 overflow-hidden border-b border-line bg-surface" aria-label="Top movers">
      {markets.length > 0 && (
        <>
          <div className="group flex h-full w-max animate-marquee items-center hover:[animation-play-state:paused] motion-reduce:animate-none">
            <div className="flex h-full items-center pl-20">
              {markets.map((m) => (
                <TickerItem key={`a-${m.id}`} m={m} />
              ))}
            </div>
            <div className="flex h-full items-center pl-20" aria-hidden="true">
              {markets.map((m) => (
                <TickerItem key={`b-${m.id}`} m={m} ghost />
              ))}
            </div>
          </div>
          <div className="pointer-events-none absolute inset-y-0 left-0 z-10 flex items-center gap-1.5 bg-linear-to-r from-surface from-70% to-transparent pl-4 pr-6 text-[11px] font-semibold uppercase tracking-wider text-yes">
            <span className="relative flex h-2 w-2">
              <span className="absolute inline-flex h-full w-full animate-ping rounded-full bg-yes/60" />
              <span className="relative inline-flex h-2 w-2 rounded-full bg-yes" />
            </span>
            Live
          </div>
          <div className="pointer-events-none absolute inset-y-0 right-0 w-12 bg-linear-to-l from-surface to-transparent" />
        </>
      )}
    </div>
  );
}
