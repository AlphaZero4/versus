// Shared API contract. Mirrors backend/internal/model/model.go — change both together.
// All timestamps are ISO 8601 strings. All arrays are always present (never null).

// ---------- Markets & voting ----------

export interface Outcome {
  id: string;
  label: string;
  probability: number; // 0..1; a market's outcomes sum to 1
  votes: number;
}

export type MarketType = "binary" | "multi";
export type MarketStatus = "open" | "closed" | "resolved";

export interface Market {
  id: string; // kebab slug
  question: string;
  description: string; // includes resolution criteria
  category: string; // Politics | Crypto | Economy | Stocks | Tech | Sports | World | Culture
  tags: string[];
  icon: string; // emoji
  type: MarketType; // binary => outcomes ids "yes" / "no"
  outcomes: Outcome[];
  totalVotes: number;
  volume24h: number; // votes in the last 24h
  change24h: number; // YES (binary) / leading (multi) outcome, percentage points (e.g. 3.2)
  endDate: string;
  createdAt: string;
  status: MarketStatus;
  resolvedOutcomeId?: string;
  tickers: string[]; // related tradable symbols, e.g. BTC-USD, NVDA
  trending: boolean;
}

export interface PricePoint {
  t: string;
  p: Record<string, number>; // outcomeId -> probability 0..1
}

export interface Vote {
  id: string;
  marketId: string;
  outcomeId: string;
  userId: string;
  stake: number;
  probabilityAtVote: number;
  createdAt: string;
}

export interface VoteRequest {
  userId: string;
  outcomeId: string;
  stake: number; // 1..100, <= user points
}

export interface User {
  id: string;
  displayName: string;
  points: number;
  votesCount: number;
  accuracy: number; // 0..1, settled questions only (0 = none yet)
}

export interface VoteResponse {
  market: Market;
  vote: Vote;
  user: User;
}

export interface VoteWithMarket extends Vote {
  market: Market;
  outcomeLabel: string;
  currentProbability: number;
}

// ---------- Discovery ----------

/** Another publisher's report of the same story. */
export interface NewsRef {
  source: string;
  url: string;
  publishedAt: string;
}

export interface NewsItem {
  id: string;
  sourceId: string; // DataSource.id that produced it
  title: string;
  source: string; // publisher display name
  url: string;
  summary: string;
  imageUrl?: string;
  category: string;
  publishedAt: string;
  sentiment: number; // -1..1
  tickers: string[];
  relatedMarketIds: string[];
  alsoIn: NewsRef[]; // other publishers with this story, first report first
}

export interface Trend {
  id: string;
  keyword: string;
  category: string;
  score: number; // 0..100 interest
  change24h: number; // percent
  sparkline: number[]; // 24 points
  relatedMarketIds: string[];
}

/** A place with trending searches: country (IN), region (IN-KA) or US metro (501). */
export interface TrendLocation {
  code: string;
  name: string;
  group: string;
}

/** One trending Google search. */
export interface LiveTopic {
  title: string;
  traffic: number; // approximate searches, a lower bound
  first: number; // traffic when the server first saw it; lower than traffic = rising
  startedAt: string;
  news: { title: string; url: string; source: string }[];
}

export interface LiveTrends {
  location: TrendLocation;
  updatedAt: string;
  stale: boolean; // last refresh failed; topics are older
  topics: LiveTopic[];
}

/** Daily Wikipedia page views for the article matching a search. */
export interface TrendInterest {
  query: string;
  lang: string;
  title: string; // "" = nothing found
  url: string;
  matches: { title: string; description: string | null }[];
  points: { date: string; views: number; spike: boolean; ratio: number }[]; // ratio: vs previous 7-day average
}

export interface TopItem {
  title: string;
  lang: string;
  url: string;
  views: number;
  ratio: number; // vs the day before; 0 = unknown
  new: boolean; // not on the previous day's list, so ratio is a lower bound
}

/** A country's most-read Wikipedia articles on one day. */
export interface TopRead {
  country: string;
  date: string; // "" = not published for this country
  items: TopItem[];
}

export interface SearchResults {
  query: string;
  markets: Market[];
  news: NewsItem[];
  trends: Trend[];
}

export interface CategoryInfo {
  id: string; // "all" or lower-case category name
  name: string;
  count: number;
}

// ---------- Trading signals ----------

export type SignalDirection = "BULLISH" | "BEARISH" | "NEUTRAL";

export interface Signal {
  marketId: string;
  question: string;
  category: string;
  tickers: string[];
  outcomeId: string;
  outcomeLabel: string;
  probability: number; // 0..1
  votes: number; // all votes the odds rest on
  change1h: number; // percentage points
  change24h: number; // percentage points
  voteVelocity: number; // votes / hour (24h)
  conviction: number; // avg stake of recent votes, 0..100 (0 = no votes)
  newsSentiment: number; // -1..1
  score: number; // -100..100, from vote momentum
  direction: SignalDirection;
  updatedAt: string;
}

// ---------- Pluggable data sources ----------

export type SourceStatus = "idle" | "ok" | "error" | "disabled";

export interface DataSource {
  id: string;
  name: string;
  kind: string; // plugin kind: "rss" | "gdelt" | "json" | "webhook" | ...
  url?: string;
  category?: string; // default category for items ("" = auto-detect)
  enabled: boolean;
  intervalSec: number; // poll interval for pull kinds
  options?: Record<string, string>;
  createdAt: string;
  // runtime status
  status: SourceStatus;
  lastFetchedAt?: string;
  lastError?: string;
  itemCount: number;
}

/** Body of POST /sources (name + kind required) and PATCH /sources/:id (partial; kind immutable). */
export interface DataSourceInput {
  name?: string;
  kind?: string;
  url?: string;
  category?: string;
  enabled?: boolean;
  intervalSec?: number;
  options?: Record<string, string>;
}

/** Config-form field. key "url" maps to DataSource.url; any other key maps to options[key]. */
export interface SourceField {
  key: string;
  label: string;
  placeholder?: string;
  help?: string;
  required: boolean;
}

export interface SourceKind {
  kind: string;
  label: string;
  description: string;
  pull: boolean; // true: polled every intervalSec; false: push via /ingest
  fields: SourceField[];
}

export interface SourcePreset {
  group: string;
  name: string;
  kind: string;
  url?: string;
  category?: string;
  options?: Record<string, string>;
  note?: string;
}

export interface IngestItem {
  title: string;
  url: string;
  summary?: string;
  source?: string;
  category?: string;
  imageUrl?: string;
  publishedAt?: string;
  tickers?: string[];
  sentiment?: number;
}

export interface IngestResponse {
  accepted: number;
  source: DataSource;
}
