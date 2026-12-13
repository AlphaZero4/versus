import { Link } from "react-router-dom";
import { Flame } from "lucide-react";
import type { Trend } from "../lib/types";
import { signed } from "../lib/format";
import Sparkline from "./Sparkline";

export default function TrendCard({ trend }: { trend: Trend }) {
  const up = trend.change24h >= 0;
  const score = Math.max(0, Math.min(100, trend.score));
  const hot = score >= 75;

  return (
    <Link
      to={`/search?q=${encodeURIComponent(trend.keyword)}`}
      className="card group flex min-w-0 flex-col gap-3 p-3.5 transition-colors hover:border-accent/50 hover:bg-surface-2/50"
    >
      <div className="flex items-start justify-between gap-2">
        <div className="min-w-0">
          <div className="flex items-center gap-1.5">
            {hot && <Flame size={14} className="shrink-0 text-warn" aria-label="Hot" />}
            <span className="truncate font-semibold text-ink group-hover:text-accent">{trend.keyword}</span>
          </div>
          <div className="mt-0.5 text-xs text-muted">{trend.category}</div>
        </div>
        <span
          className={`num shrink-0 rounded-md px-1.5 py-0.5 text-xs font-semibold ${
            up ? "bg-yes/15 text-yes" : "bg-no/15 text-no"
          }`}
          title="Interest change, 24h"
        >
          {signed(trend.change24h)}%
        </span>
      </div>

      <div className="flex items-end justify-between gap-3">
        <div className="min-w-0">
          <div className="text-[10px] font-medium uppercase tracking-wider text-muted">Interest</div>
          <div className="num text-xl font-semibold leading-tight">{Math.round(score)}</div>
        </div>
        <Sparkline data={trend.sparkline} width={104} height={34} className="shrink-0" />
      </div>

      <div className="h-1 overflow-hidden rounded-full bg-surface-2" aria-hidden="true">
        <div className="h-full rounded-full bg-accent" style={{ width: `${score}%` }} />
      </div>
    </Link>
  );
}
