package sources

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"versus/internal/model"
)

// fakeSink is a minimal thread-safe model.NewsSink.
type fakeSink struct {
	mu      sync.Mutex
	news    map[string]map[string]model.NewsItem
	markets []model.Market
}

func newFakeSink(markets ...model.Market) *fakeSink {
	return &fakeSink{news: map[string]map[string]model.NewsItem{}, markets: markets}
}

func (s *fakeSink) UpsertNews(id string, items []model.NewsItem) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.news[id] == nil {
		s.news[id] = map[string]model.NewsItem{}
	}
	for _, it := range items {
		s.news[id][it.ID] = it
	}
}

func (s *fakeSink) RemoveSourceNews(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.news, id)
}

func (s *fakeSink) SourceNewsCount(id string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.news[id])
}

func (s *fakeSink) MarketsSnapshot() []model.Market {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.markets)
}

func (s *fakeSink) items(id string) []model.NewsItem {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []model.NewsItem
	for _, it := range s.news[id] {
		out = append(out, it)
	}
	return out
}

func newTestManager(t *testing.T, sink *fakeSink, initial string) (*Manager, http.Handler, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "sources.json")
	if initial != "" {
		if err := os.WriteFile(path, []byte(initial), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	m, err := NewManager(sink, path)
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	m.RegisterRoutes(mux)
	return m, mux, path
}

func call(t *testing.T, h http.Handler, method, path string, body any, hdr map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	var rd io.Reader
	switch b := body.(type) {
	case nil:
	case string:
		rd = strings.NewReader(b)
	default:
		j, err := json.Marshal(b)
		if err != nil {
			t.Fatal(err)
		}
		rd = bytes.NewReader(j)
	}
	req := httptest.NewRequest(method, path, rd)
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder, wantCode int) T {
	t.Helper()
	if rec.Code != wantCode {
		t.Fatalf("status %d, want %d: %s", rec.Code, wantCode, rec.Body.String())
	}
	var v T
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatalf("decode %q: %v", rec.Body.String(), err)
	}
	return v
}

func readConfig(t *testing.T, path string) []map[string]any {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var cfg []map[string]any
	if err := json.Unmarshal(data, &cfg); err != nil {
		t.Fatal(err)
	}
	return cfg
}

func TestBootstrapDefaults(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "sources.json")
	m, err := NewManager(newFakeSink(), path)
	if err != nil {
		t.Fatal(err)
	}
	cfg := readConfig(t, path)
	eq(t, "default count", len(cfg), 4)
	for _, c := range cfg {
		if _, ok := c["status"]; ok {
			t.Error("runtime status must not be persisted")
		}
	}
	mux := http.NewServeMux()
	m.RegisterRoutes(mux)
	list := decode[[]model.DataSource](t, call(t, mux, "GET", "/api/sources", nil, nil), 200)
	eq(t, "first", list[0].Name, "Sample feed")
	eq(t, "sample interval", list[0].IntervalSec, 300)
	eq(t, "status", list[0].Status, "idle")
	eq(t, "verge", list[1].URL, "https://www.theverge.com/rss/index.xml")
	eq(t, "wapo category", list[3].Category, "Economy")

	// Reloading keeps the same IDs.
	m2, err := NewManager(newFakeSink(), path)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := m2.srcs[list[2].ID]; !ok {
		t.Error("IDs must be stable across reloads")
	}
}

func TestShippedConfigLoadsUnchanged(t *testing.T) {
	shipped, err := os.ReadFile("../../data/sources.json")
	if err != nil {
		t.Fatal(err)
	}
	m, _, path := newTestManager(t, newFakeSink(), string(shipped))
	eq(t, "sources", len(m.srcs), 4)
	if after, _ := os.ReadFile(path); !bytes.Equal(after, shipped) {
		t.Error("a valid config must not be rewritten on load")
	}
}

func TestKindsAndPresets(t *testing.T) {
	_, h, _ := newTestManager(t, newFakeSink(), "[]")
	kinds := decode[[]model.SourceKind](t, call(t, h, "GET", "/api/sources/kinds", nil, nil), 200)
	var names []string
	for _, k := range kinds {
		names = append(names, k.Kind)
	}
	eq(t, "kinds", strings.Join(names, ","), "rss,json,webhook,sample")
	presets := decode[[]model.SourcePreset](t, call(t, h, "GET", "/api/sources/presets", nil, nil), 200)
	if len(presets) < 12 || presets[0].Name != "The Verge" || presets[len(presets)-1].Kind != "webhook" {
		t.Errorf("unexpected presets %+v", presets)
	}
	for _, p := range presets {
		if p.Note == "" {
			t.Errorf("preset %q has no note", p.Name)
		}
	}
}

func TestWebhookLifecycle(t *testing.T) {
	sink := newFakeSink(model.Market{ID: "btc-100k", Question: "Will Bitcoin hit $100k?", Tags: []string{"bitcoin"}, Tickers: []string{"BTC-USD"}})
	_, h, path := newTestManager(t, sink, "[]")

	// Validation errors.
	call400 := func(body any) {
		t.Helper()
		if rec := call(t, h, "POST", "/api/sources", body, nil); rec.Code != 400 || !strings.Contains(rec.Body.String(), `"error"`) {
			t.Errorf("POST %v: %d %s", body, rec.Code, rec.Body.String())
		}
	}
	call400(map[string]any{"kind": "webhook"})
	call400(map[string]any{"name": "x", "kind": "carrier-pigeon"})
	call400(map[string]any{"name": "x", "kind": "rss"}) // url required
	call400(map[string]any{"name": "x", "kind": "webhook", "category": "Astrology"})

	// Add.
	src := decode[model.DataSource](t, call(t, h, "POST", "/api/sources",
		map[string]any{"name": "My Scraper", "kind": "webhook", "options": map[string]string{"secret": "s3cret"}}, nil), 201)
	if !strings.HasPrefix(src.ID, "my-scraper-") || len(src.ID) != len("my-scraper-")+4 {
		t.Errorf("id %q", src.ID)
	}
	eq(t, "status", src.Status, "idle")
	eq(t, "enabled", src.Enabled, true)
	eq(t, "interval", src.IntervalSec, 600)
	eq(t, "masked secret", src.Options["secret"], maskedValue)
	base := "/api/sources/" + src.ID

	// List.
	list := decode[[]model.DataSource](t, call(t, h, "GET", "/api/sources", nil, nil), 200)
	eq(t, "list len", len(list), 1)

	// Patch (the masked secret round-trips unchanged; interval is clamped).
	src = decode[model.DataSource](t, call(t, h, "PATCH", base,
		map[string]any{"name": "Renamed", "intervalSec": 5, "options": map[string]string{"secret": maskedValue}}, nil), 200)
	eq(t, "renamed", src.Name, "Renamed")
	eq(t, "min interval", src.IntervalSec, 30)
	if rec := call(t, h, "PATCH", base, map[string]any{"kind": "rss"}, nil); rec.Code != 400 {
		t.Errorf("kind change: %d", rec.Code)
	}
	if rec := call(t, h, "POST", base+"/refresh", nil, nil); rec.Code != 400 {
		t.Errorf("refresh of push source: %d", rec.Code)
	}

	// Ingest.
	items := `[{"title":"Bitcoin surges past $100k","url":"https://ex.com/1","publishedAt":"2026-11-05T10:00:00Z"},
	           {"title":"Second","url":"https://ex.com/2","sentiment":-0.4,"category":"sports"}]`
	if rec := call(t, h, "POST", base+"/ingest", items, nil); rec.Code != 401 {
		t.Fatalf("missing secret: %d", rec.Code)
	}
	secret := map[string]string{secretHeader: "s3cret"}
	resp := decode[model.IngestResponse](t, call(t, h, "POST", base+"/ingest", items, secret), 200)
	eq(t, "accepted", resp.Accepted, 2)
	eq(t, "status after ingest", resp.Source.Status, "ok")
	eq(t, "itemCount", resp.Source.ItemCount, 2)
	for _, it := range sink.items(src.ID) {
		switch it.URL {
		case "https://ex.com/1":
			eq(t, "source name", it.Source, "Renamed")
			eq(t, "publishedAt", it.PublishedAt, time.Date(2026, 11, 5, 10, 0, 0, 0, time.UTC))
			if !slices.Contains(it.Tickers, "BTC-USD") || !slices.Contains(it.RelatedMarketIDs, "btc-100k") {
				t.Errorf("enrichment: %+v", it)
			}
		case "https://ex.com/2":
			eq(t, "category", it.Category, "Sports")
			eq(t, "sentiment", it.Sentiment, -0.4)
		}
	}
	resp = decode[model.IngestResponse](t, call(t, h, "POST", base+"/ingest", `{"title":"Third","url":"https://ex.com/3"}`, secret), 200)
	eq(t, "single object", resp.Accepted, 1)
	resp = decode[model.IngestResponse](t, call(t, h, "POST", base+"/ingest", `{"items":[{"title":"Fourth","url":"https://ex.com/4"}]}`, secret), 200)
	eq(t, "wrapped", resp.Source.ItemCount, 4)
	if rec := call(t, h, "POST", base+"/ingest", `"nope"`, secret); rec.Code != 400 {
		t.Errorf("bad body: %d", rec.Code)
	}

	// Disable removes items and blocks ingest; re-enable goes back to idle.
	src = decode[model.DataSource](t, call(t, h, "PATCH", base, map[string]any{"enabled": false}, nil), 200)
	eq(t, "disabled status", src.Status, "disabled")
	eq(t, "items removed", sink.SourceNewsCount(src.ID), 0)
	if rec := call(t, h, "POST", base+"/ingest", items, secret); rec.Code != 409 {
		t.Errorf("ingest while disabled: %d", rec.Code)
	}
	src = decode[model.DataSource](t, call(t, h, "PATCH", base, map[string]any{"enabled": true}, nil), 200)
	eq(t, "re-enabled status", src.Status, "idle")
	eq(t, "persisted name", readConfig(t, path)[0]["name"], "Renamed")

	// Delete.
	decode[model.IngestResponse](t, call(t, h, "POST", base+"/ingest", items, secret), 200)
	if rec := call(t, h, "DELETE", base, nil, nil); rec.Code != 204 {
		t.Fatalf("delete: %d", rec.Code)
	}
	eq(t, "items after delete", sink.SourceNewsCount(src.ID), 0)
	eq(t, "config after delete", len(readConfig(t, path)), 0)
	if rec := call(t, h, "DELETE", base, nil, nil); rec.Code != 404 {
		t.Errorf("second delete: %d", rec.Code)
	}
	if rec := call(t, h, "POST", base+"/ingest", items, secret); rec.Code != 404 {
		t.Errorf("ingest after delete: %d", rec.Code)
	}
}

func TestJSONSourceFetchAndRefresh(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer t0k" {
			http.Error(w, "nope", http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"data":{"articles":[
		  {"headline":"Nvidia shares jump on AI chip demand","link":"https://ex.com/nv","description":"<p>Strong quarter</p>",
		   "published_at":1793887200,"source":{"name":"Ex Wire"},"urlToImage":"https://ex.com/nv.jpg"},
		  {"title":"","link":""}]}}`)
	}))
	defer srv.Close()

	sink := newFakeSink()
	m, h, _ := newTestManager(t, sink, "[]")
	src := decode[model.DataSource](t, call(t, h, "POST", "/api/sources", map[string]any{
		"name": "Scraper", "kind": "json", "url": srv.URL, "options": map[string]string{"authHeader": "Bearer t0k"},
	}, nil), 201)
	eq(t, "masked auth", src.Options["authHeader"], maskedValue)
	m.bg.Wait() // creation fetches asynchronously

	items := sink.items(src.ID)
	if len(items) != 1 {
		t.Fatalf("got %d items", len(items))
	}
	it := items[0]
	eq(t, "title", it.Title, "Nvidia shares jump on AI chip demand")
	eq(t, "source", it.Source, "Ex Wire")
	eq(t, "image", it.ImageURL, "https://ex.com/nv.jpg")
	eq(t, "summary", it.Summary, "Strong quarter")
	eq(t, "date", it.PublishedAt, time.Date(2026, 11, 5, 14, 0, 0, 0, time.UTC))
	if !slices.Contains(it.Tickers, "NVDA") {
		t.Errorf("tickers %v", it.Tickers)
	}

	got := decode[model.DataSource](t, call(t, h, "POST", "/api/sources/"+src.ID+"/refresh", nil, nil), 200)
	eq(t, "refresh status", got.Status, "ok")
	eq(t, "refresh count", got.ItemCount, 1)
	if got.LastFetchedAt == nil {
		t.Error("lastFetchedAt not set")
	}
	if rec := call(t, h, "POST", "/api/sources/"+src.ID+"/ingest", `[]`, nil); rec.Code != 400 {
		t.Errorf("ingest into pull source: %d", rec.Code)
	}

	// A failing fetch records the error but keeps the old items.
	decode[model.DataSource](t, call(t, h, "PATCH", "/api/sources/"+src.ID, map[string]any{"options": map[string]string{"authHeader": "Bearer wrong"}}, nil), 200)
	m.bg.Wait()
	got = decode[model.DataSource](t, call(t, h, "GET", "/api/sources/"+src.ID, nil, nil), 200)
	eq(t, "error status", got.Status, "error")
	if !strings.Contains(got.LastError, "401") {
		t.Errorf("lastError %q", got.LastError)
	}
	eq(t, "items kept", got.ItemCount, 1)
}
