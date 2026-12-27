import { useEffect, useId, useMemo, useState } from "react";
import { Area, CartesianGrid, ComposedChart, Line, ResponsiveContainer, Tooltip, XAxis, YAxis } from "recharts";
import { api, type HistoryRange } from "../lib/api";
import { pct } from "../lib/format";
import type { Outcome, PricePoint } from "../lib/types";
import { outcomeColor } from "./ProbabilityBar";

const RANGES: { id: HistoryRange; label: string }[] = [
  { id: "1d", label: "1D" },
  { id: "1w", label: "1W" },
  { id: "1m", label: "1M" },
  { id: "all", label: "ALL" },
];

const MUTED = "#8b97ab";
const GRID = "#242d3f";
const BG = "#0b0e14";

type Row = { t: number } & Record<string, number | null>;

const fmtAxis = (t: number, range: HistoryRange) => {
  const d = new Date(t);
  return range === "1d"
    ? d.toLocaleTimeString("en-US", { hour: "numeric", minute: "2-digit" })
    : d.toLocaleDateString("en-US", { month: "short", day: "numeric" });
};

const fmtFull = (t: number) =>
  new Date(t).toLocaleString("en-US", { month: "short", day: "numeric", hour: "numeric", minute: "2-digit" });

export default function PriceChart({
  marketId,
  outcomes,
  height = 260,
  refreshKey = 0,
}: {
  marketId: string;
  outcomes: Outcome[];
  height?: number;
  refreshKey?: number;
}) {
  const [range, setRange] = useState<HistoryRange>("1w");
  const [points, setPoints] = useState<PricePoint[] | null>(null);
  const [error, setError] = useState(false);
  const [loading, setLoading] = useState(true);
  const gradId = `pc-${useId().replace(/[^a-zA-Z0-9_-]/g, "")}`;

  useEffect(() => {
    setPoints(null);
  }, [marketId]);

  useEffect(() => {
    let alive = true;
    setLoading(true);
    api
      .history(marketId, range)
      .then((p) => {
        if (!alive) return;
        setPoints(p);
        setError(false);
      })
      .catch(() => {
        if (alive) setError(true);
      })
      .finally(() => {
        if (alive) setLoading(false);
      });
    return () => {
      alive = false;
    };
  }, [marketId, range, refreshKey]);

  const binary = outcomes.length === 2 && outcomes.some((o) => o.id === "yes");
  const yesIdx = Math.max(0, outcomes.findIndex((o) => o.id === "yes"));
  const series = (binary ? [yesIdx] : outcomes.map((_, i) => i))
    .filter((i) => outcomes[i])
    .map((i) => ({ key: `o${i}`, o: outcomes[i], color: outcomeColor(outcomes[i], i) }));

  // Live tail: append the current probabilities so the chart ends at "now".
  const liveKey = outcomes.map((o) => `${o.id}:${o.probability}`).join("|");
  const data = useMemo<Row[]>(() => {
    if (!points) return [];
    const rows: Row[] = points.map((pt) => {
      const row: Row = { t: new Date(pt.t).getTime() };
      outcomes.forEach((o, i) => {
        const v = pt.p[o.id];
        row[`o${i}`] = typeof v === "number" ? Math.round(v * 10000) / 100 : null;
      });
      return row;
    });
    const now = Date.now();
    if (outcomes.length && rows.length && rows[rows.length - 1].t < now) {
      const live: Row = { t: now };
      outcomes.forEach((o, i) => {
        live[`o${i}`] = Math.round(o.probability * 10000) / 100;
      });
      rows.push(live);
    }
    return rows;
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [points, liveKey]);

  return (
    <div className="w-full min-w-0">
      <div className="mb-3 flex flex-wrap items-center justify-between gap-2">
        {binary ? (
          <div className="flex items-center gap-1.5 text-xs text-muted">
            <span className="h-2 w-2 rounded-full bg-yes" />
            {series[0]?.o.label ?? "Yes"} probability
          </div>
        ) : (
          <div className="flex min-w-0 flex-wrap items-center gap-x-3 gap-y-1">
            {series.map((s) => (
              <span key={s.key} className="inline-flex min-w-0 items-center gap-1.5 text-xs">
                <span className="h-2 w-2 shrink-0 rounded-full" style={{ backgroundColor: s.color }} />
                <span className="max-w-[140px] truncate text-muted">{s.o.label}</span>
                <span className="num font-semibold text-ink">{pct(s.o.probability)}</span>
              </span>
            ))}
          </div>
        )}
        <div className="ml-auto flex shrink-0 gap-0.5 rounded-lg bg-surface-2 p-0.5" role="tablist" aria-label="Chart range">
          {RANGES.map((r) => (
            <button
              key={r.id}
              type="button"
              role="tab"
              aria-selected={range === r.id}
              onClick={() => setRange(r.id)}
              className={`rounded-md px-2.5 py-1 text-xs font-semibold transition-colors ${
                range === r.id ? "bg-surface text-ink shadow-sm" : "text-muted hover:text-ink"
              }`}
            >
              {r.label}
            </button>
          ))}
        </div>
      </div>

      <div className={`relative transition-opacity ${loading && points ? "opacity-60" : ""}`} style={{ height }}>
        {!points ? (
          error ? (
            <div className="grid h-full place-items-center rounded-lg border border-dashed border-line text-xs text-muted">
              Couldn't load price history
            </div>
          ) : (
            <div className="h-full w-full animate-pulse rounded-lg bg-surface-2/60" />
          )
        ) : data.length === 0 ? (
          <div className="grid h-full place-items-center rounded-lg border border-dashed border-line text-xs text-muted">
            No history yet
          </div>
        ) : (
          <ResponsiveContainer width="100%" height="100%">
            <ComposedChart data={data} margin={{ top: 6, right: 0, bottom: 0, left: 0 }}>
              <defs>
                <linearGradient id={gradId} x1="0" y1="0" x2="0" y2="1">
                  <stop offset="0%" stopColor="#22c55e" stopOpacity={0.35} />
                  <stop offset="100%" stopColor="#22c55e" stopOpacity={0} />
                </linearGradient>
              </defs>
              <CartesianGrid vertical={false} stroke={GRID} strokeDasharray="3 4" />
              <XAxis
                dataKey="t"
                type="number"
                scale="time"
                domain={["dataMin", "dataMax"]}
                tickFormatter={(v: number) => fmtAxis(v, range)}
                tick={{ fill: MUTED, fontSize: 11 }}
                axisLine={false}
                tickLine={false}
                minTickGap={48}
                tickMargin={8}
              />
              <YAxis
                domain={[0, 100]}
                ticks={[0, 25, 50, 75, 100]}
                tickFormatter={(v: number) => `${v}%`}
                orientation="right"
                tick={{ fill: MUTED, fontSize: 11 }}
                axisLine={false}
                tickLine={false}
                width={40}
              />
              <Tooltip
                isAnimationActive={false}
                cursor={{ stroke: MUTED, strokeDasharray: "3 3" }}
                content={({ active, payload, label }) => {
                  if (!active || !payload || payload.length === 0) return null;
                  const items = [...payload].sort((a, b) => Number(b.value ?? 0) - Number(a.value ?? 0));
                  return (
                    <div className="rounded-lg border border-line bg-surface-2/95 px-3 py-2 text-xs shadow-xl shadow-black/40 backdrop-blur">
                      <div className="mb-1.5 text-muted">{fmtFull(Number(label))}</div>
                      {items.map((it) => (
                        <div key={String(it.dataKey)} className="flex items-center gap-2 py-0.5">
                          <span className="h-2 w-2 shrink-0 rounded-full" style={{ backgroundColor: it.color }} />
                          <span className="max-w-[160px] truncate text-ink/80">{it.name}</span>
                          <span className="num ml-auto pl-4 font-semibold text-ink">{Number(it.value).toFixed(1)}%</span>
                        </div>
                      ))}
                    </div>
                  );
                }}
              />
              {/* Steps, because the odds hold still between votes. */}
              {binary && series[0] ? (
                <Area
                  type="stepAfter"
                  dataKey={series[0].key}
                  name={series[0].o.label}
                  stroke="#22c55e"
                  strokeWidth={2}
                  fill={`url(#${gradId})`}
                  dot={false}
                  activeDot={{ r: 4, strokeWidth: 2, stroke: BG }}
                  isAnimationActive={false}
                  connectNulls
                />
              ) : (
                series.map((s) => (
                  <Line
                    key={s.key}
                    type="stepAfter"
                    dataKey={s.key}
                    name={s.o.label}
                    stroke={s.color}
                    strokeWidth={2}
                    dot={false}
                    activeDot={{ r: 4, strokeWidth: 2, stroke: BG }}
                    isAnimationActive={false}
                    connectNulls
                  />
                ))
              )}
            </ComposedChart>
          </ResponsiveContainer>
        )}
      </div>
    </div>
  );
}
