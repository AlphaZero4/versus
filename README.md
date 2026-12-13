# Versus

Crowd-prediction markets in the style of Polymarket and Kalshi. People search trends and news, then vote with **points** (not money) on what happens next. The crowd's odds, momentum and news sentiment come back out as **trading signals**.

> Prototype: everything is in memory (a restart resets votes and users), there is no auth (each browser gets an anonymous id), and simulated crowd activity keeps the odds moving.

## Run it

```bash
# API: Go 1.23+, standard library only. Serves http://localhost:8787
cd backend && go run ./cmd/server
```

```bash
# Web: Node 20+. Serves http://localhost:5173 and proxies /api to :8787
cd frontend && npm install && npm run dev
```

## Layout

| Area | Where |
|---|---|
| Shared JSON contract | `backend/internal/model/model.go` ↔ `frontend/src/lib/types.ts` |
| Markets, voting, odds history, crowd simulator, signals | `backend/internal/store` |
| REST API, CORS, logging | `backend/internal/api`, `backend/cmd/server` |
| Plug-and-play data sources | `backend/internal/sources`, `docs/DATA_SOURCES.md` |
| Demo data | `backend/internal/seed` |
| UI pages | `frontend/src/pages`: Markets, Market detail, Search, Explore (trends & news), Signals, Sources, Portfolio |

## Data sources (plug and play)

- **In the UI:** open `/sources`. Add a preset (The Verge, Washington Post, TechCrunch, CoinDesk, BBC, Hacker News and more) or a custom RSS, JSON or webhook source. From there you can enable, disable, refresh or delete any source. Deleting or disabling a source removes its items.
- **Config file:** `backend/data/sources.json`. Changes from the UI or API are saved here automatically.
- **Your own scraper:** either expose a JSON endpoint and add a `json` source (Versus polls it), or push items to Versus:
  ```bash
  curl -X POST http://localhost:8787/api/sources/<source-id>/ingest \
    -H 'Content-Type: application/json' \
    -d '{"items":[{"title":"Headline","url":"https://example.com/a","summary":"..."}]}'
  ```
- **A new source type:** add one Go file in `backend/internal/sources` that implements `Plugin` and calls `Register()` in `init()`. It shows up in the UI automatically.

Every item is normalized before it is stored: tickers are detected, sentiment is scored, and the item is linked to related markets. That is how outside news feeds the signals.

## API (all under `/api`)

| Method & path | Purpose |
|---|---|
| `GET /markets?category=&q=&sort=trending\|volume\|new\|ending` | List markets |
| `GET /markets/{id}` · `/markets/{id}/history?range=1d\|1w\|1m\|all` · `/markets/{id}/news` | Market detail, odds history, related news |
| `POST /markets/{id}/vote` `{userId, outcomeId, stake}` | Vote with points |
| `GET /categories` · `/trends` · `/news?category=&q=&sourceId=` · `/search?q=` | Discovery |
| `GET /signals?category=&ticker=` · `/signals/export.csv` | Trading signals as JSON or CSV |
| `GET /users/{id}` · `/users/{id}/votes` · `/leaderboard` | Users |
| `GET/POST /sources` · `PATCH/DELETE /sources/{id}` · `POST /sources/{id}/refresh` · `POST /sources/{id}/ingest` · `GET /sources/kinds` · `GET /sources/presets` | Data sources |

## Trading signals

You get one signal per open market. Each signal reports the crowd probability, its change over 1h and 24h, vote velocity, conviction (average stake), and the sentiment of related news. These combine into a score from −100 to 100 with a direction of BULLISH, BEARISH or NEUTRAL, tagged with the related tickers. The signals are not financial advice.
