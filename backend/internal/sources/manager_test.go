package sources

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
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
	m.gap = 0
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
	for _, c := range readConfig(t, path) {
		if _, ok := c["status"]; ok {
			t.Error("runtime status must not be persisted")
		}
	}
	mux := http.NewServeMux()
	m.RegisterRoutes(mux)
	list := decode[[]model.DataSource](t, call(t, mux, "GET", "/api/sources", nil, nil), 200)
	eq(t, "first", list[0].Name, "BBC World")
	eq(t, "category", list[0].Category, "World")
	eq(t, "status", list[0].Status, "idle")
	if len(list) < 80 {
		t.Errorf("only %d default sources", len(list))
	}
	for _, s := range list {
		if s.Kind == "sample" || s.Kind == "gdelt" || strings.Contains(s.URL, "localhost") {
			t.Errorf("%s must not be on by default", s.Name)
		}
	}

	// Reloading keeps the same IDs.
	m2, err := NewManager(newFakeSink(), path)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := m2.srcs[list[2].ID]; !ok {
		t.Error("IDs must be stable across reloads")
	}
}

func TestValidConfigLoadsUnchanged(t *testing.T) {
	const cfg = `[{"id":"a","name":"A","kind":"rss","url":"https://ex.com/feed","enabled":true,"intervalSec":600,"createdAt":"2026-11-05T00:00:00Z"}]`
	m, _, path := newTestManager(t, newFakeSink(), cfg)
	eq(t, "sources", len(m.srcs), 1)
	if after, _ := os.ReadFile(path); string(after) != cfg {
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
	eq(t, "kinds", strings.Join(names, ","), "rss,gdelt,json,webhook")
	presets := decode[[]model.SourcePreset](t, call(t, h, "GET", "/api/sources/presets", nil, nil), 200)
	seen := map[string]bool{}
	for _, p := range presets {
		plugin, ok := Get(p.Kind)
		if !ok || p.Group == "" || seen[p.Name] || p.URL != "" && seen[p.URL] {
			t.Errorf("preset %q: unknown kind, no group, or a duplicate", p.Name)
			continue
		}
		seen[p.Name], seen[p.URL] = true, true
		if err := plugin.Validate(model.DataSource{Name: p.Name, Kind: p.Kind, URL: p.URL, Options: p.Options}); err != nil {
			t.Errorf("preset %q: %v", p.Name, err)
		}
		if p.Category != "" && canonicalCategory(p.Category) != p.Category {
			t.Errorf("preset %q: category %q", p.Name, p.Category)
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

const testFeed = `<rss><channel><item><title>Fed holds rates</title><link>https://ex.com/fed</link></item></channel></rss>`

func addFeed(t *testing.T, h http.Handler, name, url string) model.DataSource {
	t.Helper()
	return decode[model.DataSource](t, call(t, h, "POST", "/api/sources", map[string]any{"name": name, "kind": "rss", "url": url}, nil), 201)
}

func getSource(t *testing.T, h http.Handler, id string) model.DataSource {
	t.Helper()
	return decode[model.DataSource](t, call(t, h, "GET", "/api/sources/"+id, nil, nil), 200)
}

func TestUnchangedFeedIsNotSentAgain(t *testing.T) {
	var full, unchanged int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("If-None-Match") == `"v1"` {
			unchanged++
			w.WriteHeader(http.StatusNotModified)
			return
		}
		full++
		w.Header().Set("ETag", `"v1"`)
		io.WriteString(w, testFeed)
	}))
	defer srv.Close()
	sink := newFakeSink()
	m, h, _ := newTestManager(t, sink, "[]")
	src := addFeed(t, h, "Feed", srv.URL)
	m.bg.Wait()
	// Disabling drops the items, so they must come back although the site says "not modified".
	call(t, h, "PATCH", "/api/sources/"+src.ID, map[string]any{"enabled": false}, nil)
	call(t, h, "PATCH", "/api/sources/"+src.ID, map[string]any{"enabled": true}, nil)
	m.bg.Wait()
	if got := getSource(t, h, src.ID); got.Status != "ok" || got.ItemCount != 1 || full != 1 || unchanged != 1 {
		t.Errorf("%+v, %d full and %d unchanged answers; want 1 item, 1 and 1", got, full, unchanged)
	}
}

func TestUndatedItemsAreNotAllBreakingNews(t *testing.T) {
	titles := []string{"b", "a"}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		io.WriteString(w, "<rss><channel>")
		for _, s := range titles {
			fmt.Fprintf(w, "<item><title>%s</title><link>https://ex.com/%s</link></item>", s, s)
		}
		io.WriteString(w, "</channel></rss>")
	}))
	defer srv.Close()
	sink := newFakeSink()
	m, h, _ := newTestManager(t, sink, "[]")
	src := addFeed(t, h, "Feed", srv.URL)
	m.bg.Wait()
	titles = []string{"c", "b", "a"}
	age := map[string]time.Duration{}
	for _, it := range sink.items(src.ID) {
		age[it.Title] = time.Since(it.PublishedAt).Round(time.Hour)
	}
	call(t, h, "POST", "/api/sources/"+src.ID+"/refresh", nil, nil)
	for _, it := range sink.items(src.ID) {
		if it.Title == "c" {
			age["c"] = time.Since(it.PublishedAt).Round(time.Hour)
		}
	}
	if age["b"] != 0 || age["a"] != time.Hour || age["c"] != 0 {
		t.Errorf("ages %v; want the first batch an hour apart, and later items new", age)
	}
}

func TestBacksOffWhenRefused(t *testing.T) {
	calls, status, retry := 0, http.StatusTooManyRequests, ""
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls++
		w.Header().Set("Retry-After", retry)
		w.WriteHeader(status)
		io.WriteString(w, testFeed)
	}))
	defer srv.Close()
	m, h, _ := newTestManager(t, newFakeSink(), "[]")
	src := addFeed(t, h, "Feed", srv.URL)
	m.bg.Wait()
	st := m.srcs[src.ID]
	eq(t, "first pause", st.wait, defaultInterval*time.Second)

	got := decode[model.DataSource](t, call(t, h, "POST", "/api/sources/"+src.ID+"/refresh", nil, nil), 200)
	if calls != 1 || !strings.Contains(got.LastError, "429") || !strings.Contains(got.LastError, "next try after") {
		t.Errorf("refresh during the pause: %d requests, %q; want no new request and the time of the next one", calls, got.LastError)
	}

	again := func() {
		st.lastAttempt, st.notBefore = time.Time{}, time.Time{}
		m.pollDue()
		m.bg.Wait()
	}
	again()
	eq(t, "second pause", st.wait, 2*defaultInterval*time.Second)
	retry = "50000"
	again()
	eq(t, "pause the site asked for", st.wait, 50000*time.Second)
	status, retry = http.StatusOK, ""
	again()
	if st.wait != 0 || !st.notBefore.IsZero() || st.src.Status != "ok" {
		t.Errorf("after a success: wait %v, status %s", st.wait, st.src.Status)
	}

	// Being offline is not a refusal: keep the normal rhythm.
	srv.Close()
	again()
	if st.src.Status != "error" || st.wait != 0 {
		t.Errorf("after a network error: status %s, wait %v", st.src.Status, st.wait)
	}
}

func TestOneRequestPerSiteAtATime(t *testing.T) {
	var mu sync.Mutex
	now, most, calls := 0, 0, 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		mu.Lock()
		now++
		calls++
		most = max(most, now)
		mu.Unlock()
		time.Sleep(5 * time.Millisecond)
		mu.Lock()
		now--
		mu.Unlock()
		io.WriteString(w, testFeed)
	}))
	defer srv.Close()
	m, h, _ := newTestManager(t, newFakeSink(), "[]")
	for _, p := range []string{"/a", "/b", "/c", "/d"} {
		addFeed(t, h, p, srv.URL+p)
	}
	m.bg.Wait()
	if most != 1 || calls != 4 {
		t.Errorf("%d requests at once, %d in total; want 1 and 4", most, calls)
	}

	m.gap = time.Hour
	e := addFeed(t, h, "/e", srv.URL+"/e")
	m.bg.Wait()
	addFeed(t, h, "/f", srv.URL+"/f")
	m.bg.Wait()
	call(t, h, "POST", "/api/sources/"+e.ID+"/refresh", nil, nil)
	m.bg.Wait()
	eq(t, "requests while the site rests", calls, 5)
	clear(m.free)
	m.pollDue()
	m.bg.Wait()
	eq(t, "the refresh gets its turn later", m.srcs[e.ID].lastAttempt.IsZero(), false)
}

func TestRefreshKeepsTheFetchLimit(t *testing.T) {
	var mu sync.Mutex
	now, most := 0, 0
	m, h, _ := newTestManager(t, newFakeSink(), "[]")
	var refreshes sync.WaitGroup
	for range maxFetches + 6 { // each server is its own site
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			mu.Lock()
			now++
			most = max(most, now)
			mu.Unlock()
			time.Sleep(20 * time.Millisecond)
			mu.Lock()
			now--
			mu.Unlock()
			io.WriteString(w, testFeed)
		}))
		defer srv.Close()
		id := addFeed(t, h, "Feed", srv.URL).ID
		refreshes.Add(1)
		go func() {
			defer refreshes.Done()
			call(t, h, "POST", "/api/sources/"+id+"/refresh", nil, nil)
		}()
	}
	refreshes.Wait()
	m.bg.Wait()
	eq(t, "most fetches at once", most, maxFetches)
}

func TestDeleteWhileFetching(t *testing.T) {
	started, release := make(chan bool), make(chan bool)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		started <- true
		<-release
		io.WriteString(w, testFeed)
	}))
	defer srv.Close()
	sink := newFakeSink()
	m, h, _ := newTestManager(t, sink, "[]")
	src := addFeed(t, h, "Feed", srv.URL)
	<-started
	refreshed := make(chan int)
	go func() { refreshed <- call(t, h, "POST", "/api/sources/"+src.ID+"/refresh", nil, nil).Code }()
	time.Sleep(10 * time.Millisecond) // let it start waiting; it answers 404 either way
	call(t, h, "DELETE", "/api/sources/"+src.ID, nil, nil)
	release <- true
	if code := <-refreshed; code != 404 {
		t.Errorf("refresh of a deleted source = %d, want 404", code)
	}
	m.bg.Wait()
	eq(t, "items of a deleted source", sink.SourceNewsCount(src.ID), 0)
}

func TestGDELTItems(t *testing.T) {
	p, _ := Get("gdelt")
	var asked string
	g := &gdeltPlugin{json: &jsonPlugin{client: &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
		asked = r.URL.String()
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(
			`{"articles":[{"url":"https://ex.com/a","title":"Rates held","seendate":"20261227T101500Z","socialimage":"https://ex.com/a.jpg","domain":"ex.com"}]}`))}, nil
	})}}}
	src := model.DataSource{Kind: "gdelt", Options: map[string]string{"query": `"interest rates" sourcelang:english`}}
	items, err := g.Fetch(context.Background(), src)
	if err != nil || len(items) != 1 {
		t.Fatalf("%v, %v", items, err)
	}
	eq(t, "publisher", items[0].Source, "ex.com")
	eq(t, "time", items[0].PublishedAt, time.Date(2026, 12, 27, 10, 15, 0, 0, time.UTC))
	if !strings.HasPrefix(asked, gdeltAPI) || !strings.Contains(asked, "query=%22interest+rates%22+sourcelang%3Aenglish") {
		t.Errorf("asked %s", asked)
	}
	if p.Validate(model.DataSource{}) == nil {
		t.Error("search words must be required")
	}
}

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
