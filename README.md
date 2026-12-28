# Versus

Crowd-prediction markets in the style of Polymarket and Kalshi. People search trends and news, then vote with **points** (not money) on what happens next. The crowd's odds, momentum and news sentiment come back out as **trading signals**.

**Public site: https://alphazero4.github.io/versus/**

| | Public site | On your computer |
|---|---|---|
| Voting, odds, charts, signals, CSV export | Yes | Yes |
| Votes | Stay in each visitor's browser, so everyone sees only their own | In one file, shared by every browser on this computer |
| Trends | Most read on Wikipedia by country, interest over time | Also Google's trending searches by country, state and US city |
| News and its 88 feeds, your own sources, demo mode | No. Many publishers allow personal use only | Yes |

> Non-commercial. The local API answers requests from this computer and nothing else, because there is no sign-in: each browser just gets an anonymous id. Odds move on real votes only. Paying out questions that have ended is not built yet, so staked points do not come back.

## Run it

You need **Go 1.23+** and **Node 20+**. There are no keys, accounts or databases to set up.

1. Get the code:

   ```bash
   git clone https://github.com/AlphaZero4/versus.git && cd versus
   ```

2. Start the API and leave it running. It serves http://localhost:8787:

   ```bash
   cd backend && go run ./cmd/server
   ```

3. In a second terminal, from the `versus` folder, start the web app:

   ```bash
   cd frontend && npm install && npm run dev
   ```

4. Open **http://localhost:5173**. The first headlines arrive within seconds; all feeds take a few minutes.

To check the API on its own: `curl -s localhost:8787/api/health`. To stop, press Ctrl+C in both terminals. Your votes
and sources stay in `backend/data`.

| Problem | Fix |
|---|---|
| "Can't reach the Versus API" | The API from step 2 is not running. Start it, then press Retry |
| `address already in use` | Another program has port 8787 or 5173. Stop it. The web app expects the API on 8787 |

Settings are environment variables of the API, for example `DEMO=1 go run ./cmd/server`:

| Setting | Default | What it does |
|---|---|---|
| `PORT` | `8787` | API port |
| `DATA_DIR` | `data` (inside `backend/`) | Holds `votes.jsonl` (your votes, back it up), `my-sources.json` and `trends.json`. Not in git |
| `DEMO=1` | off | Made-up crowd, odds and headlines, for showing the UI. Uses its own source list and saves no votes |

## The public site

GitHub Pages serves files only, so the Go API is compiled to WebAssembly and runs inside the page. Voting rules and
odds are the same code as in the local version. News sources are not part of that build.

A push to `main` tests, builds and publishes the site (`.github/workflows/deploy.yml`); a pull request only tests and
builds. To try the public version on your computer you need **Go 1.24+**. From the `versus` folder:

```bash
cd frontend && npm install && npm run build:site && npm run preview:site
```

Then open http://localhost:4173/versus/. The first visit downloads about 3.5 MB.

## Layout

| Area | Where |
|---|---|
| Shared JSON contract | `backend/internal/model/model.go` ↔ `frontend/src/lib/types.ts` |
| Markets, voting, odds history, story merging, signals, demo simulator | `backend/internal/store` |
| REST API, local-only check, logging | `backend/internal/api`, `backend/cmd/server` |
| The same API inside the page, for the public site | `backend/cmd/web`, `frontend/src/lib/browserApi.ts`, `frontend/src/lib/site.ts` |
| Plug-and-play data sources | `backend/internal/sources`, `docs/DATA_SOURCES.md` |
| Starter questions, demo data | `backend/internal/seed` |
| UI pages | `frontend/src/pages`: Markets, Market detail, Search, Explore (news), Trends, Signals, Sources, Portfolio |

## Data sources (plug and play)

A new install starts with 88 free feeds that need no key: world news, US politics, business, central banks and regulators, crypto, technology, science, sport, film and TV, and India. Many publishers allow personal use only, so check their terms before you share Versus.

- **In the UI:** open `/sources`. Add a preset, a whole group of presets, or a custom RSS, GDELT, JSON or webhook source. From there you can enable, disable, refresh or delete any source. Deleting or disabling a source removes its items.
- **Config file:** `backend/data/my-sources.json`. Changes from the UI or API are saved here automatically.
- **Your own scraper:** either expose a JSON endpoint and add a `json` source (Versus polls it), or push items to Versus:
  ```bash
  curl -X POST http://localhost:8787/api/sources/<source-id>/ingest \
    -H 'Content-Type: application/json' \
    -d '{"items":[{"title":"Headline","url":"https://example.com/a","summary":"..."}]}'
  ```
- **A new source type:** add one Go file in `backend/internal/sources` that implements `Plugin` and calls `Register()` in `init()`. It shows up in the UI automatically.

Every item is normalized before it is stored: tickers are detected, sentiment is scored, and the item is linked to related markets. Signals show that sentiment next to each question's odds.

When several publishers report the same story, Versus shows it once with links to the others, and it counts once in a signal's news sentiment. Headlines are compared by the words they share, so a very differently worded report stays separate. So do two headlines that differ in one word, because that word is often the country or company.

## Trends by location

The Trends page uses real, free data with no API key. Code: `backend/internal/trends`.

| Shown | Source | Limits |
|---|---|---|
| Trending searches with volume | Google Trends trending RSS | Ten newest per request, collected for 24 hours. Countries; states or regions of India, the US, the UK, Australia and Canada; 34 US cities. No city data outside the US |
| Interest over time and spikes | Wikipedia daily page views | Worldwide, one point a day. It counts readers, not searches |
| Most read by country | Wikipedia page views per country | One list a day. Some countries, such as Russia, are not published |

A spike is a day with at least 100 views, above 1.5x the previous week's average and more than 3 standard deviations
from it. Google blocks an address that asks too often, so results are cached for 10 minutes and a refusal pauses all
Google requests for 15 minutes, doubling up to 2 hours. Collected topics and the pause survive a restart.

## API (all under `/api`)

| Method & path | Purpose |
|---|---|
| `GET /markets?category=&q=&sort=trending\|volume\|new\|ending` | List markets |
| `GET /markets/{id}` · `/markets/{id}/history?range=1d\|1w\|1m\|all` · `/markets/{id}/news` | Market detail, odds history, related news |
| `POST /markets/{id}/vote` `{userId, outcomeId, stake}` | Vote with points |
| `GET /categories` · `/trends` · `/news?category=&q=&sourceId=` · `/search?q=` | Discovery |
| `GET /trends/locations` · `/trends/live?geo=` · `/trends/top?geo=` · `/trends/interest?q=&days=&title=&lang=` | Real trends by location |
| `GET /signals?category=&ticker=` · `/signals/export.csv` | Trading signals as JSON or CSV |
| `GET /users/{id}` · `/users/{id}/votes` · `/leaderboard` | Users |
| `GET/POST /sources` · `PATCH/DELETE /sources/{id}` · `POST /sources/{id}/refresh` · `POST /sources/{id}/ingest` · `GET /sources/kinds` · `GET /sources/presets` | Data sources |

## Trading signals

You get one signal per open market. Each signal reports the crowd probability, how many votes it rests on, its change over 1h and 24h, vote velocity, conviction (average stake), and the sentiment of related news. The changes and the velocity make a score from −100 to 100 with a direction of BULLISH, BEARISH or NEUTRAL, tagged with the related tickers. Conviction and news sentiment are shown but not scored: a cheerful headline does not make an answer likelier.

With few votes the score mostly repeats your own opinion: one 25-point vote on a quiet question is enough for BULLISH. Nobody has tested yet whether these signals predict anything. They are not financial advice.
