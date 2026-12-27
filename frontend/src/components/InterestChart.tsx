import { useEffect, useId, useState } from "react";
import { Area, CartesianGrid, ComposedChart, ReferenceDot, ResponsiveContainer, Tooltip, XAxis, YAxis } from "recharts";
import { api } from "../lib/api";
import { compact } from "../lib/format";
import type { TrendInterest } from "../lib/types";

const RANGES: [number, string][] = [
  [7, "7D"],
  [30, "30D"],
  [90, "90D"],
  [365, "1Y"],
];

const MUTED = "#8b97ab";
const GRID = "#242d3f";
const SURFACE = "#121722";
const ACCENT = "#5b7cfa";
const WARN = "#f59e0b";

const fmtDay = (d: string, year = false) =>
  new Date(`${d}T00:00:00Z`).toLocaleDateString("en-US", {
    month: "short",
    day: "numeric",
    year: year ? "numeric" : undefined,
    timeZone: "UTC",
  });

/** Daily interest in one topic, with unusual days marked. Remount it (key) for a new topic. */
export default function InterestChart({ query, article, lang }: { query: string; article?: string; lang?: string }) {
  const [days, setDays] = useState(30);
  const [title, setTitle] = useState(article); // Wikipedia article; undefined = best match for query
  const [data, setData] = useState<TrendInterest | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [loading, setLoading] = useState(true);
  const gradId = `ic-${useId().replace(/[^a-zA-Z0-9_-]/g, "")}`;

  useEffect(() => {
    let alive = true;
    setLoading(true);
    api
      .trendInterest({ q: query, title, lang, days })
      .then((d) => {
        if (!alive) return;
        setData(d);
        setError(null);
      })
      .catch((e: unknown) => alive && setError(e instanceof Error ? e.message : String(e)))
      .finally(() => alive && setLoading(false));
    return () => {
      alive = false;
    };
  }, [query, title, lang, days]);

  const points = (!error && data?.points) || []; // after a failed range change the old points would mislead
  const spikes = points.filter((p) => p.spike);
  const others = (data?.matches ?? []).filter((m) => m.title !== data?.title).slice(0, 4);

  return (
    <section className="card flex min-w-0 flex-col gap-3 p-4" aria-label={`Interest in ${query}`}>
      <div className="flex flex-wrap items-start justify-between gap-2">
        <div className="min-w-0">
          <h2 className="break-words text-lg font-semibold">{query}</h2>
          {data?.title && (
            <p className="mt-0.5 text-xs text-muted">
              Daily views worldwide of the Wikipedia article{" "}
              <a href={data.url} target="_blank" rel="noopener noreferrer" className="text-accent hover:underline">
                {data.title}
              </a>
            </p>
          )}
        </div>
        <div className="flex shrink-0 gap-0.5 rounded-lg bg-surface-2 p-0.5" role="group" aria-label="Chart range">
          {RANGES.map(([d, label]) => (
            <button
              key={d}
              type="button"
              aria-pressed={days === d}
              onClick={() => setDays(d)}
              className={`rounded-md px-2.5 py-1 text-xs font-semibold transition-colors ${days === d ? "bg-accent text-white" : "text-muted hover:text-ink"}`}
            >
              {label}
            </button>
          ))}
        </div>
      </div>

      <div className={`h-60 min-w-0 transition-opacity ${loading && data ? "opacity-50" : ""}`}>
        {error ? (
          <Note text={error} />
        ) : !data ? (
          <div className="h-full animate-pulse rounded-lg bg-surface-2/50" role="status" aria-label="Loading" />
        ) : points.length === 0 ? (
          <Note text={`No history found for “${query}”. Try a simpler or more common name.`} />
        ) : (
          <ResponsiveContainer width="100%" height="100%">
            <ComposedChart data={points} margin={{ top: 12, right: 12, bottom: 0, left: 0 }}>
              <defs>
                <linearGradient id={gradId} x1="0" x2="0" y1="0" y2="1">
                  <stop offset="0%" stopColor={ACCENT} stopOpacity={0.25} />
                  <stop offset="100%" stopColor={ACCENT} stopOpacity={0} />
                </linearGradient>
              </defs>
              <CartesianGrid stroke={GRID} vertical={false} />
              <XAxis dataKey="date" tickFormatter={(d: string) => fmtDay(d)} tick={{ fill: MUTED, fontSize: 11 }} tickLine={false} axisLine={{ stroke: GRID }} minTickGap={40} />
              <YAxis tickFormatter={compact} tick={{ fill: MUTED, fontSize: 11 }} tickLine={false} axisLine={false} width={44} domain={[0, "auto"]} />
              <Tooltip
                isAnimationActive={false}
                cursor={{ stroke: MUTED, strokeDasharray: "3 3" }}
                content={({ active, payload }) => {
                  const p = payload?.[0]?.payload as TrendInterest["points"][number] | undefined;
                  if (!active || !p) return null;
                  return (
                    <div className="rounded-lg border border-line bg-surface-2/95 px-3 py-2 text-xs shadow-xl shadow-black/40">
                      <div className="text-muted">{fmtDay(p.date, true)}</div>
                      <div className="num mt-1 font-semibold">{p.views.toLocaleString("en-US")} views</div>
                      {p.ratio > 0 && (
                        <div className="num text-muted">
                          {p.spike && "Spike: "}
                          {p.ratio.toFixed(1)}× the previous week
                        </div>
                      )}
                    </div>
                  );
                }}
              />
              <Area
                type="linear"
                dataKey="views"
                stroke={ACCENT}
                strokeWidth={2}
                fill={`url(#${gradId})`}
                dot={false}
                activeDot={{ r: 4, strokeWidth: 2, stroke: SURFACE }}
                isAnimationActive={false}
              />
              {spikes.map((p) => (
                <ReferenceDot key={p.date} x={p.date} y={p.views} r={5} fill={WARN} stroke={SURFACE} strokeWidth={2} />
              ))}
            </ComposedChart>
          </ResponsiveContainer>
        )}
      </div>

      {points.length > 0 && (
        <p className="flex items-baseline gap-2 text-xs text-muted">
          <span className="h-2 w-2 shrink-0 rounded-full bg-warn" aria-hidden="true" />
          {spikes.length === 0
            ? "No unusual spikes in this period"
            : `${spikes.length} ${spikes.length === 1 ? "spike" : "spikes"}${spikes.length > 4 ? ", latest" : ""}: ${spikes
                .slice(-4)
                .reverse()
                .map((p) => fmtDay(p.date) + (p.ratio > 0 ? ` (${p.ratio.toFixed(1)}×)` : ""))
                .join(", ")}`}
        </p>
      )}

      {others.length > 0 && (
        <div className="flex flex-wrap items-center gap-1.5 text-xs">
          <span className="text-muted">Not the right topic?</span>
          {others.map((m) => (
            <button
              key={m.title}
              type="button"
              onClick={() => setTitle(m.title)}
              title={m.description ?? undefined}
              className="max-w-full truncate rounded-full bg-surface-2 px-2.5 py-1 text-muted hover:text-ink"
            >
              {m.title}
            </button>
          ))}
        </div>
      )}

      {points.length > 0 && (
        <details className="text-xs text-muted">
          <summary className="cursor-pointer hover:text-ink">Show as table</summary>
          <div className="mt-2 max-h-56 overflow-y-auto">
            <table className="num w-full max-w-md text-left">
              <thead>
                <tr>
                  <th className="py-1 font-medium">Date</th>
                  <th className="py-1 text-right font-medium">Views</th>
                  <th className="py-1 text-right font-medium">vs previous week</th>
                </tr>
              </thead>
              <tbody>
                {[...points].reverse().map((p) => (
                  <tr key={p.date} className="border-t border-line">
                    <td className="py-1">{fmtDay(p.date, true)}</td>
                    <td className="py-1 text-right text-ink">{p.views.toLocaleString("en-US")}</td>
                    <td className="py-1 text-right">
                      {p.ratio > 0 ? `${p.ratio.toFixed(1)}×` : "—"}
                      {p.spike && " spike"}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </details>
      )}
    </section>
  );
}

const Note = ({ text }: { text: string }) => (
  <div className="grid h-full place-items-center text-center text-sm text-muted">{text}</div>
);
