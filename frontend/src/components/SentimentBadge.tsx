import { Minus, TrendingDown, TrendingUp } from "lucide-react";
import { signed } from "../lib/format";

/** Bullish (> 0.15) / Bearish (< −0.15) / Neutral pill for a −1..1 sentiment score. */
export default function SentimentBadge({ value }: { value: number }) {
  const v = Number.isFinite(value) ? value : 0;
  const kind = v > 0.15 ? "bull" : v < -0.15 ? "bear" : "neutral";
  const Icon = kind === "bull" ? TrendingUp : kind === "bear" ? TrendingDown : Minus;
  const label = kind === "bull" ? "Bullish" : kind === "bear" ? "Bearish" : "Neutral";
  const tone =
    kind === "bull"
      ? "bg-yes/15 text-yes ring-yes/25"
      : kind === "bear"
        ? "bg-no/15 text-no ring-no/25"
        : "bg-surface-2 text-muted ring-line";

  return (
    <span
      title={`News sentiment ${signed(v, 2)}`}
      className={`inline-flex shrink-0 items-center gap-1 rounded-full px-2 py-0.5 text-[11px] font-semibold ring-1 ring-inset ${tone}`}
    >
      <Icon size={12} strokeWidth={2.5} aria-hidden="true" />
      {label}
    </span>
  );
}
