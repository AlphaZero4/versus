import { Fragment, useState } from "react";
import { Link } from "react-router-dom";
import { ArrowUpRight, BarChart3 } from "lucide-react";
import type { NewsItem, NewsRef } from "../lib/types";
import { timeAgo } from "../lib/format";
import SentimentBadge from "./SentimentBadge";

/** "btc-above-100k" -> "Btc Above 100k" */
const prettify = (id: string) =>
  id
    .split(/[-_]+/)
    .filter(Boolean)
    .map((w) => w.charAt(0).toUpperCase() + w.slice(1))
    .join(" ");

const Publisher = ({ report: r }: { report: NewsRef }) => (
  <a
    href={r.url}
    target="_blank"
    rel="noreferrer"
    title={new Date(r.publishedAt).toLocaleString()}
    className="font-medium text-ink/80 hover:text-accent"
  >
    {r.source}
  </a>
);

export default function NewsCard({ item, compact = false }: { item: NewsItem; compact?: boolean }) {
  const [imgOk, setImgOk] = useState(true);
  const showImage = !compact && !!item.imageUrl && imgOk;
  const [first, ...others] = item.alsoIn; // oldest first
  const earlier = !!first && Date.parse(first.publishedAt) < Date.parse(item.publishedAt);

  return (
    <article
      className={`card group flex min-w-0 gap-3 transition-colors hover:border-accent/40 ${compact ? "p-3" : "p-4"}`}
    >
      <div className="min-w-0 flex-1">
        <div className="flex min-w-0 items-center gap-1.5 text-xs text-muted">
          <span className="truncate font-medium text-ink/80">{item.source}</span>
          <span aria-hidden="true">·</span>
          <time
            className="shrink-0"
            dateTime={item.publishedAt}
            title={new Date(item.publishedAt).toLocaleString()}
          >
            {timeAgo(item.publishedAt)}
          </time>
          {!compact && item.category && (
            <>
              <span aria-hidden="true">·</span>
              <span className="shrink-0">{item.category}</span>
            </>
          )}
        </div>

        <a
          href={item.url}
          target="_blank"
          rel="noreferrer"
          className={`mt-1 block font-semibold leading-snug text-ink hover:text-accent ${
            compact ? "line-clamp-2 text-sm" : "line-clamp-3 text-[15px]"
          }`}
        >
          {item.title}
          <ArrowUpRight
            size={14}
            className="ml-0.5 inline-block align-text-top text-muted opacity-0 transition-opacity group-hover:opacity-100"
            aria-hidden="true"
          />
        </a>

        {!compact && item.summary && <p className="mt-1.5 line-clamp-2 text-sm text-muted">{item.summary}</p>}

        {first && (
          <p className={`mt-1.5 text-xs text-muted ${compact ? "line-clamp-1" : "line-clamp-2"}`}>
            {earlier ? "First in " : "Also in "}
            <Publisher report={first} />
            {earlier && ` ${timeAgo(first.publishedAt)}`}
            {others.map((r, i) => (
              <Fragment key={r.url}>
                {earlier && i === 0 ? ", also in " : ", "}
                <Publisher report={r} />
              </Fragment>
            ))}
          </p>
        )}

        <div className={`flex flex-wrap items-center gap-1.5 ${compact ? "mt-2" : "mt-3"}`}>
          <SentimentBadge value={item.sentiment} />
          {item.tickers.map((t) => (
            <Link
              key={t}
              to={`/signals?ticker=${encodeURIComponent(t)}`}
              title={`Signals for ${t}`}
              className="rounded-md bg-surface-2 px-1.5 py-0.5 font-mono text-[11px] font-medium text-ink/80 ring-1 ring-inset ring-line hover:text-accent hover:ring-accent/50"
            >
              {t}
            </Link>
          ))}
          {item.relatedMarketIds.map((id) => (
            <Link
              key={id}
              to={`/market/${encodeURIComponent(id)}`}
              title="Open related market"
              className="inline-flex max-w-[16rem] items-center gap-1 rounded-md bg-accent/10 px-1.5 py-0.5 text-[11px] font-medium text-accent ring-1 ring-inset ring-accent/25 hover:bg-accent/20"
            >
              <BarChart3 size={11} className="shrink-0" aria-hidden="true" />
              <span className="truncate">{prettify(id)}</span>
            </Link>
          ))}
        </div>
      </div>

      {showImage && (
        <a href={item.url} target="_blank" rel="noreferrer" className="shrink-0" tabIndex={-1} aria-hidden="true">
          <img
            src={item.imageUrl}
            alt=""
            loading="lazy"
            onError={() => setImgOk(false)}
            className="h-20 w-20 rounded-lg bg-surface-2 object-cover sm:h-24 sm:w-32"
          />
        </a>
      )}
    </article>
  );
}
