# Data sources

Versus pulls news from **plug-and-play data sources**. You add and remove sources
(The Verge, Washington Post, your own web scraper…) at runtime, without code
changes. New source *types* are one Go file.

| Kind      | Pull/push | What it does                                                                  |
|-----------|-----------|-------------------------------------------------------------------------------|
| `rss`     | pull      | Any RSS 2.0 / Atom / RDF feed. Needs `url`.                                   |
| `gdelt`   | pull      | Searches news sites worldwide for the words you give it. Free, no key.        |
| `json`    | pull      | GETs a JSON endpoint (your scraper, NewsAPI…). Field names are auto-detected. |
| `webhook` | push      | Your scraper POSTs items to `/api/sources/{id}/ingest`.                       |
| `sample`  | pull      | Made-up headlines. Exists only in demo mode (`DEMO=1`).                       |

Every item is normalised before it reaches the store. That covers a stable ID (`<sourceId>-<sha1(url)[:12]>`),
the category (the item's own, then the source's, then keyword inference), tickers, sentiment, and links to up to 3
related markets. Pull sources are polled every `intervalSec` (default 600, min 30). A failed fetch sets
`status: "error"` and `lastError` and keeps the old items. Disabling or deleting a source removes its items.
An item without a usable date, or dated in the future, gets the time it was first seen. On the first fetch after a
start nobody knows that, so undated items are spaced an hour apart in the feed's order. A changed headline at the same
address counts as a new item.

Versus goes easy on the sites it reads. It runs at most 8 fetches at once, never two at a time from one site, and
waits 5 seconds between them. *Refresh* follows the same rules, so it may take a few seconds. A feed that has not changed is not downloaded again. When a site refuses (429, 403,
503…), the source pauses for as long as the site asks, or doubles its interval up to 6 hours. `lastError` says when
the next try is, and saving the source clears the pause.

## Add / remove sources

**UI**: open *Sources*, pick a preset or a whole group, or fill in the form for any kind. The presets are listed in
`backend/internal/sources/presets.go`.

**curl** (backend on `:8787`):

```bash
# list sources (with runtime status), kinds (form schemas) and presets
curl localhost:8787/api/sources
curl localhost:8787/api/sources/kinds
curl localhost:8787/api/sources/presets

# add an RSS feed (category optional: Politics|Crypto|Economy|Stocks|Tech|Sports|World|Culture, "" = auto)
curl -X POST localhost:8787/api/sources -H 'Content-Type: application/json' \
  -d '{"name":"Washington Post — World","kind":"rss","url":"https://feeds.washingtonpost.com/rss/world","category":"World"}'

# edit / disable / re-enable / delete  (kind is immutable)
curl -X PATCH  localhost:8787/api/sources/<id> -d '{"intervalSec":300}'
curl -X PATCH  localhost:8787/api/sources/<id> -d '{"enabled":false}'
curl -X POST   localhost:8787/api/sources/<id>/refresh      # fetch as soon as the site may be asked
curl -X DELETE localhost:8787/api/sources/<id>
```

**Config file**: sources live in `backend/data/my-sources.json` (`DATA_DIR` moves the folder). The file holds a JSON
array of `{id, name, kind, url, category, enabled, intervalSec, options, createdAt}`. Runtime status is never stored.
If the file is missing it is recreated with every preset except the *Specialist* and *Your own scraper* groups.
So to start over with the current presets, stop the server and delete the file.
API changes rewrite the file atomically. To edit it by hand, stop the server first. `id` and `createdAt` may be
omitted; they are generated.

Secret-looking options (`secret`, `authHeader`, anything containing token/auth/password) come back from the API
as `********`. Sending `********` back in a PATCH keeps the stored value. There is no sign-in on `/api/sources`, and
pull sources fetch whatever URL they are given, localhost included. That is safe only because the API answers this
computer alone, so add sign-in before you open it to anyone else.

## Push from your web scraper

**Option A: webhook (push).** Create a `webhook` source and give it an optional secret:

```bash
curl -X POST localhost:8787/api/sources -H 'Content-Type: application/json' \
  -d '{"name":"My scraper","kind":"webhook","options":{"secret":"s3cret"}}'
# → {"id":"my-scraper-1f2e", ...}

curl -X POST localhost:8787/api/sources/my-scraper-1f2e/ingest \
  -H 'Content-Type: application/json' -H 'X-Versus-Secret: s3cret' \
  -d '{"items":[{
        "title":"Fed signals December rate cut",
        "url":"https://example.com/fed-cut",
        "summary":"Officials pointed to cooling inflation…",
        "source":"Example Times",
        "publishedAt":"2026-11-05T14:00:00Z",
        "imageUrl":"https://example.com/fed.jpg",
        "tickers":["TLT"],
        "sentiment":0.4
      }]}'
# → {"accepted":1,"source":{..., "status":"ok", "itemCount":1}}
```

The body can be `{"items":[...]}`, a bare array, or a single item object (≤1000 items or 10 MB per request). Only
`title` is required (`url` is strongly recommended, since it is the dedupe key). `category`, `tickers` and
`sentiment` are inferred when they are missing.
Error codes: 401 for a wrong or missing secret, 409 if the source is disabled, 400 if the source is a pull source.

**Option B: JSON (pull).** Expose your results at an HTTP endpoint and add a `json` source with that `url`. The
optional settings are `authHeader` (sent as `Authorization`) and `itemsPath` (a dot path such as `data.articles`).
By default the array is the root array or the one under `items`, `data`, `articles` or `results`. You can also set
`titleField`, `urlField`, `summaryField`, `dateField`, `imageField` and `sourceField`. Their defaults are
title|headline, url|link, summary|description|content, publishedAt|published_at|date|pubDate,
image|imageUrl|image_url and source.

## Write a new source kind (plugin)

Drop one file into `backend/internal/sources/`. It registers itself in `init()`, and the kind then appears in
`/api/sources/kinds` (and in the UI form) with no other changes. Return raw items; the manager does the IDs,
categories, tickers, sentiment and market links.

```go
package sources

import (
	"context"
	"errors"

	"versus/internal/model"
)

type redditPlugin struct{}

func init() { Register(redditPlugin{}) }

func (redditPlugin) Kind() model.SourceKind {
	return model.SourceKind{
		Kind: "reddit", Label: "Subreddit", Description: "Top posts of a subreddit.", Pull: true,
		// key "url" maps to DataSource.URL; any other key maps to DataSource.Options[key]
		Fields: []model.SourceField{{Key: "subreddit", Label: "Subreddit", Placeholder: "wallstreetbets", Required: true}},
	}
}

func (redditPlugin) Validate(src model.DataSource) error {
	if src.Options["subreddit"] == "" {
		return errors.New("subreddit is required")
	}
	return nil
}

func (redditPlugin) Fetch(ctx context.Context, src model.DataSource) ([]model.NewsItem, error) {
	// Reuse the RSS parser: every subreddit has an RSS feed.
	rss, _ := Get("rss")
	src.URL = "https://www.reddit.com/r/" + src.Options["subreddit"] + "/.rss"
	return rss.Fetch(ctx, src)
}
```

Rules: `Fetch` gets a context with a 20 s timeout, and it must be safe for concurrent use. Push-only kinds set
`Pull: false` and return `nil, nil`.
