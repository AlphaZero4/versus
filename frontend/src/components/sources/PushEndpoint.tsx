import { ShieldAlert, ShieldCheck } from "lucide-react";
import { api } from "../../lib/api";
import type { DataSource } from "../../lib/types";
import { CopyButton } from "./ui";

/** Single-quote a value for POSIX shells. */
const shq = (v: string) => `'${v.replace(/'/g, `'\\''`)}'`;

const EXAMPLE = {
  items: [
    {
      title: "Example headline from my scraper",
      url: "https://example.com/story-1",
      summary: "One-paragraph summary of the story.",
    },
  ],
};

export function curlExample(source: DataSource): string {
  const secret = source.options?.secret?.trim();
  const lines = [`curl -X POST ${shq(api.ingestUrlDirect(source.id))}`, `  -H 'Content-Type: application/json'`];
  if (secret) lines.push(`  -H ${shq(`X-Versus-Secret: ${secret}`)}`);
  lines.push(`  -d ${shq(JSON.stringify(EXAMPLE))}`);
  return lines.join(" \\\n");
}

/** Ingest URL + ready-to-paste curl example for push (webhook) sources. */
export default function PushEndpoint({ source }: { source: DataSource }) {
  const url = api.ingestUrlDirect(source.id);
  const secret = source.options?.secret?.trim();
  const curl = curlExample(source);

  return (
    <div className="mt-3 space-y-3 rounded-xl border border-line bg-bg/60 p-3">
      <div>
        <div className="mb-1.5 flex items-center justify-between gap-2">
          <span className="text-[11px] font-semibold uppercase tracking-wider text-muted">Ingest URL</span>
          <CopyButton text={url} label="Copy URL" />
        </div>
        <div className="flex min-w-0 items-center gap-2 rounded-lg border border-line bg-surface-2 px-2.5 py-2">
          <span className="shrink-0 rounded bg-yes/15 px-1.5 py-px font-mono text-[10px] font-bold text-yes">POST</span>
          <code className="min-w-0 flex-1 truncate font-mono text-xs text-ink" title={url}>
            {url}
          </code>
        </div>
      </div>

      <div>
        <div className="mb-1.5 flex items-center justify-between gap-2">
          <span className="text-[11px] font-semibold uppercase tracking-wider text-muted">curl example</span>
          <CopyButton text={curl} label="Copy curl" />
        </div>
        <pre className="max-w-full overflow-x-auto rounded-lg border border-line bg-surface-2 p-3 font-mono text-[11px] leading-relaxed text-ink/90">
          <code>{curl}</code>
        </pre>
      </div>

      <div className="space-y-1 text-xs text-muted">
        <p>
          Body: <code className="font-mono text-ink/80">{'{"items": [...]}'}</code> — each item needs{" "}
          <code className="font-mono text-ink/80">title</code> and <code className="font-mono text-ink/80">url</code>;
          optional: summary, source, category, imageUrl, publishedAt, tickers, sentiment.
        </p>
        {secret ? (
          <p className="flex items-center gap-1.5 text-yes/90">
            <ShieldCheck className="h-3.5 w-3.5 shrink-0" aria-hidden />
            Requests must send the <code className="font-mono">X-Versus-Secret</code> header.
          </p>
        ) : (
          <p className="flex items-center gap-1.5 text-warn/90">
            <ShieldAlert className="h-3.5 w-3.5 shrink-0" aria-hidden />
            No secret set — anyone who can reach this URL can push items.
          </p>
        )}
      </div>
    </div>
  );
}
