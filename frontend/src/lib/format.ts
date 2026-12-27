import type { Market, Outcome } from "./types";

/** 0.623 -> "62%" */
export const pct = (p: number, digits = 0) => `${(p * 100).toFixed(digits)}%`;

/** 12345 -> "12.3K" */
export const compact = (n: number) =>
  new Intl.NumberFormat("en", { notation: "compact", maximumFractionDigits: 1 }).format(n);

/** (1, "vote") -> "vote", (2, "vote") -> "votes" */
export const plural = (n: number, word: string) => (n === 1 ? word : `${word}s`);

/** 3.21 -> "+3.2", -1 -> "-1.0" */
export const signed = (n: number, digits = 1) => `${n > 0 ? "+" : ""}${n.toFixed(digits)}`;

export const fmtDate = (iso: string) =>
  new Date(iso).toLocaleDateString("en-US", { month: "short", day: "numeric", year: "numeric" });

export function timeAgo(iso: string): string {
  const s = Math.round((Date.now() - new Date(iso).getTime()) / 1000);
  if (s < 60) return `${Math.max(s, 0)}s ago`;
  const m = Math.round(s / 60);
  if (m < 60) return `${m}m ago`;
  const h = Math.round(m / 60);
  if (h < 24) return `${h}h ago`;
  return `${Math.round(h / 24)}d ago`;
}

export function timeUntil(iso: string): string {
  const s = Math.round((new Date(iso).getTime() - Date.now()) / 1000);
  if (s <= 0) return "Ended";
  const d = Math.floor(s / 86400);
  if (d > 60) return fmtDate(iso);
  if (d >= 1) return `${d}d left`;
  const h = Math.floor(s / 3600);
  if (h >= 1) return `${h}h left`;
  return `${Math.max(1, Math.floor(s / 60))}m left`;
}

/** YES outcome for binary markets, highest-probability outcome for multi. */
export function leadingOutcome(m: Market): Outcome {
  if (m.type === "binary") return m.outcomes.find((o) => o.id === "yes") ?? m.outcomes[0];
  return [...m.outcomes].sort((a, b) => b.probability - a.probability)[0];
}

/** Colour per outcome index (charts, bars, legends). */
export const OUTCOME_COLORS = ["#5b7cfa", "#22c55e", "#f59e0b", "#f43f5e", "#a855f7", "#06b6d4"];

export const CATEGORIES = ["Politics", "Crypto", "Economy", "Stocks", "Tech", "Sports", "World", "Culture"];
