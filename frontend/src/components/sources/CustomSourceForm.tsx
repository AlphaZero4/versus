import { useState, type FormEvent, type ReactNode } from "react";
import { KeyRound, LoaderCircle, MousePointerClick, Plus } from "lucide-react";
import { api } from "../../lib/api";
import { CATEGORIES } from "../../lib/format";
import type { DataSource, DataSourceInput, SourceField, SourceKind } from "../../lib/types";
import { InlineError, KindIcon, Toggle, btn, btnPrimary, errMsg, fmtInterval, inputCls } from "./ui";

const DEFAULT_INTERVAL = "600";
const MIN_INTERVAL = 30;

const fieldId = (key: string) => `src-field-${key}`;

function isHttpUrl(v: string): boolean {
  try {
    const u = new URL(v);
    return u.protocol === "http:" || u.protocol === "https:";
  } catch {
    return false;
  }
}

const randomSecret = () =>
  Array.from(crypto.getRandomValues(new Uint8Array(18)), (b) => b.toString(16).padStart(2, "0")).join("");

function Field({
  id,
  label,
  required = false,
  help,
  error,
  className = "",
  children,
}: {
  id: string;
  label: string;
  required?: boolean;
  help?: string;
  error?: string;
  className?: string;
  children: ReactNode;
}) {
  return (
    <div className={`min-w-0 ${className}`}>
      <label htmlFor={id} className="mb-1 flex items-center gap-1 text-xs font-medium text-ink">
        {label}
        {required && (
          <span className="text-no" aria-label="required">
            *
          </span>
        )}
      </label>
      {children}
      {error ? (
        <p id={`${id}-msg`} className="mt-1 text-xs text-no">
          {error}
        </p>
      ) : help ? (
        <p id={`${id}-msg`} className="mt-1 text-xs text-muted">
          {help}
        </p>
      ) : null}
    </div>
  );
}

interface Props {
  kinds: SourceKind[];
  loading: boolean;
  onAdded: (s: DataSource) => void;
}

export default function CustomSourceForm({ kinds, loading, onAdded }: Props) {
  const [kindId, setKindId] = useState("");
  const [name, setName] = useState("");
  const [values, setValues] = useState<Record<string, string>>({});
  const [category, setCategory] = useState("");
  const [intervalStr, setIntervalStr] = useState(DEFAULT_INTERVAL);
  const [enabled, setEnabled] = useState(true);
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [submitError, setSubmitError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  const kind = kinds.find((k) => k.kind === kindId);

  const clearError = (key: string) =>
    setErrors((prev) => {
      if (!(key in prev)) return prev;
      const next = { ...prev };
      delete next[key];
      return next;
    });

  const pickKind = (k: SourceKind) => {
    if (k.kind === kindId) return;
    setKindId(k.kind);
    setValues({});
    setErrors({});
    setSubmitError(null);
  };

  const setValue = (key: string, v: string) => {
    setValues((prev) => ({ ...prev, [key]: v }));
    clearError(key);
  };

  function validate(k: SourceKind): Record<string, string> {
    const errs: Record<string, string> = {};
    if (!name.trim()) errs.name = "Give the source a name.";
    for (const f of k.fields) {
      const v = (values[f.key] ?? "").trim();
      if (f.required && !v) errs[f.key] = `${f.label} is required.`;
      else if (f.key === "url" && v && !isHttpUrl(v)) errs[f.key] = "Enter a full http(s) URL, e.g. https://example.com/feed.xml";
    }
    if (k.pull) {
      const n = Number(intervalStr);
      if (!Number.isInteger(n) || n < MIN_INTERVAL) errs.intervalSec = `Use a whole number of seconds, at least ${MIN_INTERVAL}.`;
    }
    return errs;
  }

  async function submit(e: FormEvent) {
    e.preventDefault();
    if (!kind || busy) return;
    setSubmitError(null);
    const errs = validate(kind);
    setErrors(errs);
    const first = Object.keys(errs)[0];
    if (first) {
      document.getElementById(fieldId(first))?.focus();
      return;
    }

    const input: DataSourceInput = { name: name.trim(), kind: kind.kind, enabled, category };
    const options: Record<string, string> = {};
    for (const f of kind.fields) {
      const v = (values[f.key] ?? "").trim();
      if (!v) continue;
      if (f.key === "url") input.url = v;
      else options[f.key] = v;
    }
    if (Object.keys(options).length > 0) input.options = options;
    if (kind.pull) input.intervalSec = Number(intervalStr);

    setBusy(true);
    try {
      const created = await api.addSource(input);
      onAdded(created);
      setName("");
      setValues({});
      setCategory("");
      setIntervalStr(DEFAULT_INTERVAL);
      setEnabled(true);
    } catch (err) {
      setSubmitError(errMsg(err));
    } finally {
      setBusy(false);
    }
  }

  const inputProps = (key: string) => ({
    id: fieldId(key),
    "aria-invalid": errors[key] ? true : undefined,
    "aria-describedby": `${fieldId(key)}-msg`,
  });

  const renderField = (f: SourceField) => {
    const isUrl = f.key === "url";
    const isSecret = f.key === "secret";
    return (
      <Field
        key={f.key}
        id={fieldId(f.key)}
        label={f.label}
        required={f.required}
        help={f.help}
        error={errors[f.key]}
        className={isUrl ? "sm:col-span-2" : ""}
      >
        <div className="flex gap-2">
          <input
            {...inputProps(f.key)}
            type={isUrl ? "url" : "text"}
            inputMode={isUrl ? "url" : undefined}
            value={values[f.key] ?? ""}
            onChange={(e) => setValue(f.key, e.target.value)}
            placeholder={f.placeholder}
            autoComplete="off"
            spellCheck={false}
            className={`${inputCls} ${isUrl || isSecret ? "font-mono" : ""}`}
          />
          {isSecret && (
            <button type="button" className={`${btn} shrink-0`} onClick={() => setValue(f.key, randomSecret())}>
              <KeyRound className="h-3.5 w-3.5" aria-hidden />
              Generate
            </button>
          )}
        </div>
      </Field>
    );
  };

  if (loading && kinds.length === 0) {
    return (
      <div className="grid grid-cols-1 gap-2 sm:grid-cols-2 lg:grid-cols-4" aria-busy="true">
        {[0, 1, 2, 3].map((i) => (
          <div key={i} className="h-24 animate-pulse rounded-xl border border-line bg-surface-2/40" />
        ))}
      </div>
    );
  }

  if (kinds.length === 0) {
    return <p className="py-6 text-center text-sm text-muted">No source types are registered on the server.</p>;
  }

  return (
    <div>
      <p className="mb-2 text-xs font-medium text-muted">1 · Choose a source type</p>
      <div role="radiogroup" aria-label="Source type" className="grid grid-cols-1 gap-2 sm:grid-cols-2 lg:grid-cols-4">
        {kinds.map((k) => {
          const active = k.kind === kindId;
          return (
            <button
              key={k.kind}
              type="button"
              role="radio"
              aria-checked={active}
              onClick={() => pickKind(k)}
              className={`flex min-w-0 items-start gap-3 rounded-xl border p-3 text-left transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent/60 ${
                active ? "border-accent/70 bg-accent/10 ring-1 ring-accent/40" : "border-line bg-surface-2/40 hover:border-accent/30"
              }`}
            >
              <KindIcon kind={k.kind} size="sm" />
              <span className="min-w-0 flex-1">
                <span className="flex min-w-0 items-center gap-1.5">
                  <span className="truncate text-sm font-medium text-ink">{k.label}</span>
                  <span
                    className={`shrink-0 rounded px-1 py-px text-[10px] font-semibold uppercase tracking-wide ${
                      k.pull ? "bg-accent/15 text-accent" : "bg-yes/15 text-yes"
                    }`}
                  >
                    {k.pull ? "Pull" : "Push"}
                  </span>
                </span>
                <span className="mt-0.5 line-clamp-3 block text-xs text-muted">{k.description}</span>
              </span>
            </button>
          );
        })}
      </div>

      {!kind ? (
        <p className="mt-4 flex items-center gap-2 rounded-xl border border-dashed border-line px-4 py-5 text-sm text-muted">
          <MousePointerClick className="h-4 w-4 shrink-0" aria-hidden />
          Pick a type above to configure it.
        </p>
      ) : (
        <form noValidate onSubmit={submit} className="mt-4 rounded-xl border border-line bg-bg/40 p-3 sm:p-4">
          <p className="mb-3 text-xs font-medium text-muted">2 · Configure {kind.label}</p>
          <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
            <Field id={fieldId("name")} label="Name" required error={errors.name} help="Shown as the publisher on items.">
              <input
                {...inputProps("name")}
                value={name}
                onChange={(e) => {
                  setName(e.target.value);
                  clearError("name");
                }}
                placeholder={kind.pull ? "e.g. The Verge" : "e.g. My scraper"}
                autoComplete="off"
                className={inputCls}
              />
            </Field>

            <Field
              id={fieldId("category")}
              label="Category"
              help="Auto-detect tags each item from its text."
            >
              <select
                id={fieldId("category")}
                value={category}
                onChange={(e) => setCategory(e.target.value)}
                className={inputCls}
              >
                <option value="">Auto-detect</option>
                {CATEGORIES.map((c) => (
                  <option key={c} value={c}>
                    {c}
                  </option>
                ))}
              </select>
            </Field>

            {kind.fields.map(renderField)}

            {kind.pull && (
              <Field
                id={fieldId("intervalSec")}
                label="Poll interval (seconds)"
                error={errors.intervalSec}
                help={`Minimum ${MIN_INTERVAL}s. ${
                  Number(intervalStr) >= MIN_INTERVAL ? `Polled every ${fmtInterval(Number(intervalStr))}.` : ""
                }`}
              >
                <input
                  {...inputProps("intervalSec")}
                  type="number"
                  inputMode="numeric"
                  min={MIN_INTERVAL}
                  step={1}
                  value={intervalStr}
                  onChange={(e) => {
                    setIntervalStr(e.target.value);
                    clearError("intervalSec");
                  }}
                  className={`${inputCls} num`}
                />
              </Field>
            )}

            <div className="flex min-w-0 items-center gap-3 sm:self-start sm:pt-6">
              <Toggle checked={enabled} onChange={setEnabled} label="Enable immediately" />
              <div className="min-w-0">
                <p className="text-sm text-ink">Enable immediately</p>
                <p className="text-xs text-muted">
                  {kind.pull ? "Fetches as soon as it's saved." : "Starts accepting pushes right away."}
                </p>
              </div>
            </div>
          </div>

          <div className="mt-4 flex flex-col-reverse gap-3 border-t border-line pt-4 sm:flex-row sm:items-center sm:justify-between">
            <div className="min-w-0 flex-1">
              {submitError ? (
                <InlineError>Couldn't add source: {submitError}</InlineError>
              ) : (
                !kind.pull && (
                  <p className="text-xs text-muted">You'll get an ingest URL and a curl example once it's saved.</p>
                )
              )}
            </div>
            <button type="submit" className={btnPrimary} disabled={busy}>
              {busy ? (
                <LoaderCircle className="h-4 w-4 animate-spin" aria-hidden />
              ) : (
                <Plus className="h-4 w-4" aria-hidden />
              )}
              {busy ? "Adding…" : "Add source"}
            </button>
          </div>
        </form>
      )}
    </div>
  );
}
