import { useMemo, useState } from "react";
import { Check, ChevronDown, LoaderCircle, Plus, RefreshCw, SlidersHorizontal, Sparkles } from "lucide-react";
import { api } from "../../lib/api";
import type { DataSource, SourceKind, SourcePreset } from "../../lib/types";
import CustomSourceForm from "./CustomSourceForm";
import { InlineError, KindBadge, KindIcon, btn, errMsg } from "./ui";

type Tab = "presets" | "custom";

const addBtn =
  "inline-flex w-full items-center justify-center gap-1.5 rounded-lg border border-accent/40 bg-accent/10 px-2.5 py-1.5 text-xs font-medium text-accent transition-colors hover:bg-accent/20 disabled:pointer-events-none disabled:opacity-50 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent/60";

const normUrl = (u?: string) => (u ?? "").trim().replace(/\/+$/, "").toLowerCase();

/** A preset counts as added when a source has the same url (or same name, for url-less presets). */
export function presetAdded(p: SourcePreset, sources: DataSource[]): boolean {
  if (p.url) {
    const u = normUrl(p.url);
    return sources.some((s) => normUrl(s.url) === u);
  }
  const n = p.name.trim().toLowerCase();
  return sources.some((s) => s.name.trim().toLowerCase() === n);
}

const addPreset = (p: SourcePreset) =>
  api.addSource({
    name: p.name,
    kind: p.kind,
    url: p.url,
    category: p.category ?? "",
    options: p.options,
    enabled: true,
  });

function PresetGroup({
  name,
  presets,
  kindMap,
  sources,
  onAdded,
}: {
  name: string;
  presets: SourcePreset[];
  kindMap: Map<string, SourceKind>;
  sources: DataSource[] | null;
  onAdded: (s: DataSource) => void;
}) {
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const missing = presets.filter((p) => !presetAdded(p, sources ?? []));
  const addable = missing.filter((p) => p.kind !== "webhook"); // a push endpoint only makes sense one at a time

  const addAll = async () => {
    setBusy(true);
    setError(null);
    try {
      for (const p of addable) onAdded(await addPreset(p));
    } catch (e) {
      setError(errMsg(e));
    } finally {
      setBusy(false);
    }
  };

  return (
    <details className="group rounded-xl border border-line">
      <summary className="flex cursor-pointer list-none items-center gap-2 px-3 py-2.5 text-sm font-medium [&::-webkit-details-marker]:hidden">
        <ChevronDown className="h-4 w-4 text-muted transition-transform group-open:rotate-180" aria-hidden />
        {name}
        {sources && (
          <span className={`num ml-auto text-xs font-normal ${missing.length ? "text-muted" : "text-yes"}`}>
            {presets.length - missing.length} of {presets.length} added
          </span>
        )}
      </summary>
      <div className="space-y-3 border-t border-line p-3">
        {sources && addable.length > 1 && (
          <button type="button" onClick={addAll} disabled={busy} className={btn}>
            {busy ? (
              <LoaderCircle className="h-3.5 w-3.5 animate-spin" aria-hidden />
            ) : (
              <Plus className="h-3.5 w-3.5" aria-hidden />
            )}
            Add all {addable.length}
          </button>
        )}
        {error && <InlineError>{error}</InlineError>}
        <ul className="grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-3">
          {presets.map((p) => (
            <PresetCard
              key={`${p.kind}:${p.name}:${p.url ?? ""}`}
              preset={p}
              kind={kindMap.get(p.kind)}
              added={!missing.includes(p)}
              checking={sources === null || busy}
              onAdded={onAdded}
            />
          ))}
        </ul>
      </div>
    </details>
  );
}

function PresetCard({
  preset,
  kind,
  added,
  checking,
  onAdded,
}: {
  preset: SourcePreset;
  kind?: SourceKind;
  added: boolean;
  checking: boolean;
  onAdded: (s: DataSource) => void;
}) {
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const add = async () => {
    setBusy(true);
    setError(null);
    try {
      onAdded(await addPreset(preset));
    } catch (e) {
      setError(errMsg(e));
    } finally {
      setBusy(false);
    }
  };

  return (
    <li className="flex min-w-0 flex-col rounded-xl border border-line bg-surface-2/40 p-3 transition-colors hover:border-accent/30">
      <div className="flex min-w-0 items-start gap-3">
        <KindIcon kind={preset.kind} size="sm" />
        <div className="min-w-0 flex-1">
          <div className="flex min-w-0 flex-wrap items-center gap-1.5">
            <h4 className="min-w-0 max-w-full truncate text-sm font-medium text-ink">{preset.name}</h4>
            <KindBadge kind={preset.kind} title={kind?.label} />
          </div>
          <p className="text-[11px] text-muted">{preset.category || "Auto-detect category"}</p>
        </div>
      </div>
      {preset.note && <p className="mt-2 line-clamp-2 text-xs text-muted">{preset.note}</p>}
      {preset.url && (
        <p className="mt-1.5 truncate font-mono text-[11px] text-muted/80" title={preset.url}>
          {preset.url}
        </p>
      )}
      {error && (
        <div className="mt-2">
          <InlineError>{error}</InlineError>
        </div>
      )}
      <div className="mt-auto pt-3">
        {added ? (
          <button
            type="button"
            disabled
            className="inline-flex w-full items-center justify-center gap-1.5 rounded-lg border border-yes/30 bg-yes/10 px-2.5 py-1.5 text-xs font-medium text-yes"
          >
            <Check className="h-3.5 w-3.5" aria-hidden />
            Added
          </button>
        ) : (
          <button
            type="button"
            onClick={add}
            disabled={busy || checking}
            className={addBtn}
          >
            {busy ? (
              <LoaderCircle className="h-3.5 w-3.5 animate-spin" aria-hidden />
            ) : (
              <Plus className="h-3.5 w-3.5" aria-hidden />
            )}
            {busy ? "Adding…" : "Add"}
          </button>
        )}
      </div>
    </li>
  );
}

interface Props {
  kinds: SourceKind[];
  presets: SourcePreset[];
  /** null while the source list is still loading (preset "Added" state unknown). */
  sources: DataSource[] | null;
  metaLoading: boolean;
  metaError: string | null;
  onRetryMeta: () => void;
  onAdded: (s: DataSource) => void;
}

export default function AddSourcePanel({ kinds, presets, sources, metaLoading, metaError, onRetryMeta, onAdded }: Props) {
  const [tab, setTab] = useState<Tab>("presets");
  const kindMap = useMemo(() => new Map<string, SourceKind>(kinds.map((k) => [k.kind, k])), [kinds]);
  const groups = [...new Set(presets.map((p) => p.group))];

  const tabCls = (active: boolean) =>
    `-mb-px inline-flex items-center gap-1.5 border-b-2 px-3 py-2.5 text-sm font-medium transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent/60 ${
      active ? "border-accent text-ink" : "border-transparent text-muted hover:text-ink"
    }`;

  return (
    <section id="add-source" aria-labelledby="add-source-heading" className="card scroll-mt-24">
      <div className="flex flex-col gap-2 border-b border-line px-4 pt-4 sm:flex-row sm:items-end sm:justify-between">
        <div className="min-w-0 sm:pb-3">
          <h2 id="add-source-heading" className="text-lg font-semibold">
            Add a source
          </h2>
          <p className="text-sm text-muted">One click for popular feeds, or wire up anything that speaks RSS, JSON or HTTP.</p>
        </div>
        <div role="tablist" aria-label="Add a source" className="flex gap-1">
          <button
            type="button"
            role="tab"
            id="tab-presets"
            aria-controls="panel-add-source"
            aria-selected={tab === "presets"}
            onClick={() => setTab("presets")}
            className={tabCls(tab === "presets")}
          >
            <Sparkles className="h-4 w-4" aria-hidden />
            Presets
            {presets.length > 0 && <span className="num rounded bg-surface-2 px-1.5 text-[11px] text-muted">{presets.length}</span>}
          </button>
          <button
            type="button"
            role="tab"
            id="tab-custom"
            aria-controls="panel-add-source"
            aria-selected={tab === "custom"}
            onClick={() => setTab("custom")}
            className={tabCls(tab === "custom")}
          >
            <SlidersHorizontal className="h-4 w-4" aria-hidden />
            Custom
          </button>
        </div>
      </div>

      <div id="panel-add-source" role="tabpanel" aria-labelledby={`tab-${tab}`} className="p-4">
        {metaError && (
          <div className="mb-3 flex flex-col gap-2 sm:flex-row sm:items-center">
            <div className="min-w-0 flex-1">
              <InlineError>Couldn't load source types / presets: {metaError}</InlineError>
            </div>
            <button type="button" className={btn} onClick={onRetryMeta}>
              <RefreshCw className="h-3.5 w-3.5" aria-hidden />
              Retry
            </button>
          </div>
        )}

        {tab === "presets" ? (
          metaLoading && presets.length === 0 ? (
            <ul className="grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-3" aria-busy="true">
              {[0, 1, 2].map((i) => (
                <li key={i} className="h-36 animate-pulse rounded-xl border border-line bg-surface-2/40" />
              ))}
            </ul>
          ) : presets.length === 0 ? (
            <p className="py-6 text-center text-sm text-muted">
              No presets available — use the <span className="text-ink">Custom</span> tab to add any feed.
            </p>
          ) : (
            <>
              <p className="mb-3 text-xs text-muted">
                All free. Many publishers allow personal use only, so check their terms before you share Versus.
              </p>
              <div className="space-y-2">
                {groups.map((g) => (
                  <PresetGroup
                    key={g}
                    name={g}
                    presets={presets.filter((p) => p.group === g)}
                    kindMap={kindMap}
                    sources={sources}
                    onAdded={onAdded}
                  />
                ))}
              </div>
            </>
          )
        ) : (
          <CustomSourceForm kinds={kinds} loading={metaLoading} onAdded={onAdded} />
        )}
      </div>
    </section>
  );
}
