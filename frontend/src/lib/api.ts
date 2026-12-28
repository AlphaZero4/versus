import type {
  CategoryInfo,
  DataSource,
  DataSourceInput,
  LiveTrends,
  Market,
  NewsItem,
  PricePoint,
  SearchResults,
  Signal,
  SourceKind,
  SourcePreset,
  TopRead,
  Trend,
  TrendInterest,
  TrendLocation,
  User,
  VoteRequest,
  VoteResponse,
  VoteWithMarket,
} from "./types";
import { PUBLIC_SITE } from "./site";

/** Relative base — in dev, Vite proxies /api to the Go server on port 8787. */
export const API_BASE: string = import.meta.env.VITE_API_BASE ?? "/api";
/** Absolute origin of the Go API, for things used outside the browser (curl examples, scrapers). */
export const API_DIRECT: string = import.meta.env.VITE_API_DIRECT ?? "http://127.0.0.1:8787";

export type MarketSort = "trending" | "volume" | "new" | "ending";
export type HistoryRange = "1d" | "1w" | "1m" | "all";

type Params = Record<string, string | number | undefined | null>;

function qs(params: Params = {}): string {
  const s = new URLSearchParams();
  for (const [k, v] of Object.entries(params)) {
    if (v !== undefined && v !== null && v !== "") s.set(k, String(v));
  }
  const str = s.toString();
  return str ? `?${str}` : "";
}

const enc = encodeURIComponent;

const send = async (url: string, init?: RequestInit): Promise<Response> =>
  PUBLIC_SITE ? (await import("./browserApi")).browserFetch(url, init) : fetch(url, init);

async function http<T>(path: string, init?: RequestInit): Promise<T> {
  const res = await send(`${API_BASE}${path}`, {
    ...init,
    headers: { "Content-Type": "application/json", ...(init?.headers ?? {}) },
  });
  if (!res.ok) {
    let msg = `${res.status} ${res.statusText}`;
    try {
      const body = (await res.json()) as { error?: string };
      if (body?.error) msg = body.error;
    } catch {
      /* non-JSON error body */
    }
    throw new Error(msg);
  }
  if (res.status === 204) return undefined as T;
  return (await res.json()) as T;
}

const body = (data: unknown): RequestInit => ({ body: JSON.stringify(data) });

export const api = {
  health: () => http<{ status: string; demo: boolean; time: string }>("/health"),

  // Markets & voting
  categories: () => http<CategoryInfo[]>("/categories"),
  markets: (p: { category?: string; sort?: MarketSort; q?: string; limit?: number } = {}) =>
    http<Market[]>(`/markets${qs(p)}`),
  market: (id: string) => http<Market>(`/markets/${enc(id)}`),
  history: (id: string, range: HistoryRange = "1w") =>
    http<PricePoint[]>(`/markets/${enc(id)}/history${qs({ range })}`),
  marketNews: (id: string) => http<NewsItem[]>(`/markets/${enc(id)}/news`),
  vote: (id: string, req: VoteRequest) =>
    http<VoteResponse>(`/markets/${enc(id)}/vote`, { method: "POST", ...body(req) }),

  // Discovery
  trends: (p: { category?: string } = {}) => http<Trend[]>(`/trends${qs(p)}`),
  trendLocations: () => http<TrendLocation[]>("/trends/locations"),
  liveTrends: (geo: string) => http<LiveTrends>(`/trends/live${qs({ geo })}`),
  topRead: (geo: string) => http<TopRead>(`/trends/top${qs({ geo })}`),
  trendInterest: (p: { q: string; title?: string; lang?: string; days: number }) => http<TrendInterest>(`/trends/interest${qs(p)}`),
  news: (p: { category?: string; q?: string; sourceId?: string; limit?: number } = {}) =>
    http<NewsItem[]>(`/news${qs(p)}`),
  search: (q: string) => http<SearchResults>(`/search${qs({ q })}`),

  // Trading signals
  signals: (p: { category?: string; ticker?: string } = {}) => http<Signal[]>(`/signals${qs(p)}`),
  signalsCsv: async (p: { category?: string; ticker?: string } = {}) => {
    const res = await send(`${API_BASE}/signals/export.csv${qs(p)}`);
    if (!res.ok) throw new Error(`${res.status} ${res.statusText}`);
    return res.blob();
  },

  // Users
  user: (id: string) => http<User>(`/users/${enc(id)}`),
  userVotes: (id: string) => http<VoteWithMarket[]>(`/users/${enc(id)}/votes`),
  leaderboard: () => http<User[]>("/leaderboard"),

  // Pluggable data sources
  sources: () => http<DataSource[]>("/sources"),
  sourceKinds: () => http<SourceKind[]>("/sources/kinds"),
  sourcePresets: () => http<SourcePreset[]>("/sources/presets"),
  addSource: (input: DataSourceInput) => http<DataSource>("/sources", { method: "POST", ...body(input) }),
  updateSource: (id: string, patch: DataSourceInput) =>
    http<DataSource>(`/sources/${enc(id)}`, { method: "PATCH", ...body(patch) }),
  deleteSource: (id: string) => http<void>(`/sources/${enc(id)}`, { method: "DELETE" }),
  refreshSource: (id: string) => http<DataSource>(`/sources/${enc(id)}/refresh`, { method: "POST" }),
  /** Absolute push endpoint for webhook sources (for scrapers / curl). */
  ingestUrlDirect: (id: string) => `${API_DIRECT}/api/sources/${enc(id)}/ingest`,
};
