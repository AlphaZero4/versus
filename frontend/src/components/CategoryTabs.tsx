import type { CategoryInfo } from "../lib/types";

/** Horizontally scrollable pill tabs with counts. */
export default function CategoryTabs({
  categories,
  value,
  onChange,
}: {
  categories: CategoryInfo[];
  value: string;
  onChange: (id: string) => void;
}) {
  return (
    <div className="min-w-0 overflow-x-auto [scrollbar-width:none] [&::-webkit-scrollbar]:hidden">
      <div className="flex w-max gap-1.5 pb-0.5" role="tablist" aria-label="Categories">
        {categories.map((c) => {
          const active = c.id === value;
          return (
            <button
              key={c.id}
              type="button"
              role="tab"
              aria-selected={active}
              onClick={() => onChange(c.id)}
              className={`inline-flex shrink-0 items-center gap-1.5 rounded-full border px-3 py-1.5 text-sm font-medium transition-colors ${
                active
                  ? "border-accent/60 bg-accent/15 text-ink"
                  : "border-line bg-surface text-muted hover:bg-surface-2 hover:text-ink"
              }`}
            >
              {c.name}
              <span
                className={`num rounded-full px-1.5 py-px text-[11px] leading-4 ${
                  active ? "bg-accent/30 text-ink" : "bg-surface-2 text-muted"
                }`}
              >
                {c.count}
              </span>
            </button>
          );
        })}
      </div>
    </div>
  );
}
