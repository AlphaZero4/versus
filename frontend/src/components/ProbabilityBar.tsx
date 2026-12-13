import type { Outcome } from "../lib/types";
import { OUTCOME_COLORS, pct } from "../lib/format";

const YES = "#22c55e";
const NO = "#f43f5e";

/** Binary → yes green / no red; otherwise the shared palette by outcome index. */
export function outcomeColor(outcome: Pick<Outcome, "id">, index: number): string {
  if (outcome.id === "yes") return YES;
  if (outcome.id === "no") return NO;
  return OUTCOME_COLORS[(index < 0 ? 0 : index) % OUTCOME_COLORS.length];
}

/** Segmented probability bar (segments sized by probability, coloured per outcome). */
export default function ProbabilityBar({ outcomes, className = "" }: { outcomes: Outcome[]; className?: string }) {
  const segments = outcomes
    .map((o, i) => ({ o, color: outcomeColor(o, i) }))
    .filter(({ o }) => o.probability > 0);

  return (
    <div
      role="img"
      aria-label={outcomes.map((o) => `${o.label} ${pct(o.probability)}`).join(", ")}
      className={`flex h-2 w-full gap-0.5 overflow-hidden rounded-full bg-surface-2 ${className}`}
    >
      {segments.map(({ o, color }) => (
        <div
          key={o.id}
          title={`${o.label} · ${pct(o.probability)}`}
          className="h-full min-w-[2px] transition-[flex-grow] duration-500 ease-out"
          style={{ flexGrow: o.probability, flexBasis: 0, backgroundColor: color }}
        />
      ))}
    </div>
  );
}
