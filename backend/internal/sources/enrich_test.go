package sources

import (
	"crypto/sha1"
	"encoding/hex"
	"slices"
	"testing"
	"time"

	"versus/internal/model"
)

var testMarkets = []model.Market{
	{ID: "btc-100k", Question: "Will Bitcoin close above $100k in 2026?", Tags: []string{"bitcoin", "crypto"}, Tickers: []string{"BTC-USD"}},
	{ID: "fed-cut-dec", Question: "Will the Fed cut interest rates in December?", Tags: []string{"fed", "rates"}, Tickers: []string{"TLT"}},
	{ID: "nba-finals", Question: "Who will win the NBA Finals?", Tags: []string{"nba", "basketball"}},
}

func TestEnrichItem(t *testing.T) {
	now := time.Date(2026, 11, 5, 12, 0, 0, 0, time.UTC)
	src := model.DataSource{ID: "wire-1a2b", Name: "Example Wire"}
	idx := indexMarkets(testMarkets)

	it, ok := enrichItem(src, model.NewsItem{
		Title:   "Bitcoin surges to record high as crypto rally gains steam",
		URL:     "https://example.com/x",
		Summary: "<p>Traders &amp; funds pile in</p>",
	}, false, idx, now)
	if !ok {
		t.Fatal("item dropped")
	}
	sum := sha1.Sum([]byte("https://example.com/x"))
	eq(t, "id", it.ID, "wire-1a2b-"+hex.EncodeToString(sum[:])[:12])
	eq(t, "sourceId", it.SourceID, "wire-1a2b")
	eq(t, "source", it.Source, "Example Wire")
	eq(t, "summary", it.Summary, "Traders & funds pile in")
	eq(t, "category", it.Category, "Crypto")
	if !slices.Contains(it.Tickers, "BTC-USD") {
		t.Errorf("tickers %v missing BTC-USD", it.Tickers)
	}
	if it.Sentiment <= 0 || it.Sentiment > 1 {
		t.Errorf("sentiment %v, want positive", it.Sentiment)
	}
	if !slices.Contains(it.RelatedMarketIDs, "btc-100k") || slices.Contains(it.RelatedMarketIDs, "nba-finals") {
		t.Errorf("related %v", it.RelatedMarketIDs)
	}
	eq(t, "publishedAt default", it.PublishedAt, now)

	// Given values win; Fed keywords map to TLT and the Fed market.
	s := -0.5
	it, _ = enrichItem(src, model.NewsItem{
		Title: "Fed officials weigh interest rate path", Category: "sports", Tickers: []string{" nvda "}, Sentiment: s,
	}, true, idx, now)
	eq(t, "given category", it.Category, "Sports")
	eq(t, "given sentiment", it.Sentiment, -0.5)
	if !slices.Contains(it.Tickers, "NVDA") || !slices.Contains(it.Tickers, "TLT") {
		t.Errorf("tickers %v", it.Tickers)
	}
	if !slices.Contains(it.RelatedMarketIDs, "fed-cut-dec") {
		t.Errorf("related %v missing fed-cut-dec", it.RelatedMarketIDs)
	}

	// Source category is the default; nothing matched -> non-nil empty slices.
	it, _ = enrichItem(model.DataSource{ID: "x", Name: "X", Category: "Tech"}, model.NewsItem{Title: "A quiet afternoon"}, false, idx, now)
	eq(t, "source category", it.Category, "Tech")
	if it.Tickers == nil || it.RelatedMarketIDs == nil {
		t.Error("slices must be non-nil")
	}
	it, _ = enrichItem(model.DataSource{ID: "x"}, model.NewsItem{Title: "A quiet afternoon"}, false, idx, now)
	eq(t, "fallback category", it.Category, "World")

	if _, ok := enrichItem(src, model.NewsItem{URL: "https://example.com/empty"}, false, idx, now); ok {
		t.Error("item without title or summary should be dropped")
	}
	it, _ = enrichItem(src, model.NewsItem{Title: "x", URL: "javascript:alert(1)"}, false, idx, now)
	eq(t, "unsafe url", it.URL, "")
}

func TestEnrichBatchDedupes(t *testing.T) {
	raw := []model.NewsItem{
		{Title: "One", URL: "https://example.com/1"},
		{Title: "One again", URL: "https://example.com/1"},
		{Title: "Two", URL: "https://example.com/2"},
	}
	out := enrichBatch(model.DataSource{ID: "s"}, raw, nil, nil, time.Now())
	eq(t, "deduped count", len(out), 2)
}

func TestInferCategory(t *testing.T) {
	cases := map[string]string{
		"Senate passes bill as White House pushes election reform": "Politics",
		"Nvidia unveils new AI chip for data centers":              "Tech",
		"Lakers beat Celtics in NBA overtime thriller":             "Sports",
		"Inflation cools as Federal Reserve holds rates":           "Economy",
		"Ukraine and Russia agree to ceasefire talks":              "World",
		"Taylor Swift album breaks streaming records":              "Culture",
		"Ethereum ETF inflows lift crypto prices":                  "Crypto",
		"Wall Street stocks slip after earnings":                   "Stocks",
	}
	for title, want := range cases {
		if got := inferCategory(normalizeText(title), " "); got != want {
			t.Errorf("inferCategory(%q) = %s, want %s", title, got, want)
		}
	}
}
