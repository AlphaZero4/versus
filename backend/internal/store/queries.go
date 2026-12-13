package store

import (
	"sort"
	"strings"
	"unicode"

	"versus/internal/model"
)

var categoryOrder = []string{"Politics", "Crypto", "Economy", "Stocks", "Tech", "Sports", "World", "Culture"}

var stopwords = map[string]bool{
	"a": true, "an": true, "and": true, "are": true, "at": true, "be": true, "by": true, "for": true,
	"in": true, "is": true, "it": true, "of": true, "on": true, "or": true, "the": true, "to": true,
	"vs": true, "what": true, "who": true, "will": true, "with": true,
}

// matchCategory: "" or "all" matches everything; otherwise the category name
// or its lower-case id, case-insensitively.
func matchCategory(cat, filter string) bool {
	filter = strings.TrimSpace(filter)
	return filter == "" || strings.EqualFold(filter, "all") || strings.EqualFold(cat, filter)
}

// normalize lower-cases s and turns every non-alphanumeric rune into a space,
// padded with spaces so that " "+token matches a word prefix.
func normalize(s string) string {
	var b strings.Builder
	b.Grow(len(s) + 2)
	b.WriteByte(' ')
	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		} else {
			b.WriteByte(' ')
		}
	}
	b.WriteByte(' ')
	return b.String()
}

// tokens splits a query into distinct search tokens, dropping stopwords and
// one-letter tokens unless nothing else is left.
func tokens(q string) []string {
	seen := map[string]bool{}
	var keep, all []string
	for _, t := range strings.Fields(normalize(q)) {
		if seen[t] {
			continue
		}
		seen[t] = true
		all = append(all, t)
		if len(t) >= 2 && !stopwords[t] {
			keep = append(keep, t)
		}
	}
	if len(keep) == 0 {
		return all
	}
	return keep
}

// countMatches counts tokens that prefix-match a word of the normalised haystack.
func countMatches(hay string, toks []string) int {
	n := 0
	for _, t := range toks {
		if strings.Contains(hay, " "+t) {
			n++
		}
	}
	return n
}

func marketText(m model.Market) string {
	parts := []string{m.Question, m.Description, m.Category}
	parts = append(parts, m.Tags...)
	parts = append(parts, m.Tickers...)
	for _, o := range m.Outcomes {
		parts = append(parts, o.Label)
	}
	return normalize(strings.Join(parts, " "))
}

func newsText(n model.NewsItem) string {
	parts := append([]string{n.Title, n.Summary, n.Source}, n.Tickers...)
	return normalize(strings.Join(parts, " "))
}

func hasTicker(list []string, t string) bool {
	for _, x := range list {
		if strings.EqualFold(x, t) {
			return true
		}
	}
	return false
}

func relatedTo(n model.NewsItem, m model.Market) bool {
	for _, id := range n.RelatedMarketIDs {
		if id == m.ID {
			return true
		}
	}
	for _, t := range n.Tickers {
		if hasTicker(m.Tickers, t) {
			return true
		}
	}
	return false
}

// relatedNews picks up to limit items (from all, newest first) linked to m.
func relatedNews(m model.Market, all []model.NewsItem, limit int) []model.NewsItem {
	out := make([]model.NewsItem, 0)
	for _, n := range all {
		if relatedTo(n, m) {
			out = append(out, copyNews(n))
			if len(out) == limit {
				break
			}
		}
	}
	return out
}

// ListMarkets filters by category and query (every token must match) and
// sorts by trending (default) | volume | new | ending. limit defaults to 50.
func (s *Store) ListMarkets(category, q, sortBy string, limit int) []model.Market {
	s.mu.RLock()
	defer s.mu.RUnlock()
	toks := tokens(q)
	list := make([]*marketState, 0, len(s.order))
	for _, id := range s.order {
		ms := s.markets[id]
		if !matchCategory(ms.m.Category, category) {
			continue
		}
		if len(toks) > 0 && countMatches(marketText(ms.m), toks) < len(toks) {
			continue
		}
		list = append(list, ms)
	}
	switch strings.ToLower(strings.TrimSpace(sortBy)) {
	case "volume":
		sort.SliceStable(list, func(i, j int) bool { return list[i].m.TotalVotes > list[j].m.TotalVotes })
	case "new":
		sort.SliceStable(list, func(i, j int) bool { return list[i].m.CreatedAt.After(list[j].m.CreatedAt) })
	case "ending":
		sort.SliceStable(list, func(i, j int) bool { return list[i].m.EndDate.Before(list[j].m.EndDate) })
	default:
		sort.SliceStable(list, func(i, j int) bool {
			a, b := list[i].m, list[j].m
			if a.Trending != b.Trending {
				return a.Trending
			}
			return a.Volume24h > b.Volume24h
		})
	}
	if limit <= 0 {
		limit = 50
	}
	if len(list) > limit {
		list = list[:limit]
	}
	out := make([]model.Market, 0, len(list))
	for _, ms := range list {
		out = append(out, copyMarket(ms.m))
	}
	return out
}

// Categories lists "all" plus every non-empty category in canonical order.
func (s *Store) Categories() []model.CategoryInfo {
	s.mu.RLock()
	defer s.mu.RUnlock()
	counts := map[string]int{}
	names := map[string]string{}
	var extra []string
	for _, id := range s.order {
		cat := s.markets[id].m.Category
		key := strings.ToLower(cat)
		if key == "" {
			continue
		}
		if counts[key] == 0 {
			names[key] = cat
			known := false
			for _, c := range categoryOrder {
				if strings.EqualFold(c, cat) {
					known = true
					break
				}
			}
			if !known {
				extra = append(extra, key)
			}
		}
		counts[key]++
	}
	out := []model.CategoryInfo{{ID: "all", Name: "All", Count: len(s.order)}}
	for _, c := range categoryOrder {
		if n := counts[strings.ToLower(c)]; n > 0 {
			out = append(out, model.CategoryInfo{ID: strings.ToLower(c), Name: c, Count: n})
		}
	}
	for _, key := range extra {
		out = append(out, model.CategoryInfo{ID: key, Name: names[key], Count: counts[key]})
	}
	return out
}

// MarketNews returns up to 20 news items linked to a market, newest first.
func (s *Store) MarketNews(id string) ([]model.NewsItem, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	ms, ok := s.markets[id]
	if !ok {
		return nil, notFound(id)
	}
	return relatedNews(ms.m, s.allNews(), 20), nil
}

// News lists news newest first, filtered by category, query (every token must
// match) and source. limit defaults to 50.
func (s *Store) News(category, q, sourceID string, limit int) []model.NewsItem {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if limit <= 0 {
		limit = 50
	}
	toks := tokens(q)
	out := make([]model.NewsItem, 0)
	for _, n := range s.allNews() {
		if sourceID != "" && n.SourceID != sourceID {
			continue
		}
		if !matchCategory(n.Category, category) {
			continue
		}
		if len(toks) > 0 && countMatches(newsText(n), toks) < len(toks) {
			continue
		}
		out = append(out, copyNews(n))
		if len(out) == limit {
			break
		}
	}
	return out
}

// Trends lists trends (optionally by category), highest score first.
func (s *Store) Trends(category string) []model.Trend {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]model.Trend, 0, len(s.trends))
	for _, ts := range s.trends {
		if matchCategory(ts.t.Category, category) {
			out = append(out, copyTrend(ts.t))
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Score > out[j].Score })
	return out
}

// Search ranks markets, news and trends by the number of matched query tokens.
func (s *Store) Search(q string) model.SearchResults {
	q = strings.TrimSpace(q)
	res := model.SearchResults{Query: q, Markets: []model.Market{}, News: []model.NewsItem{}, Trends: []model.Trend{}}
	toks := tokens(q)
	if len(toks) == 0 {
		return res
	}
	s.mu.RLock()
	defer s.mu.RUnlock()

	type marketHit struct {
		ms    *marketState
		score float64
	}
	var mh []marketHit
	for _, id := range s.order {
		ms := s.markets[id]
		n := countMatches(marketText(ms.m), toks)
		if n == 0 {
			continue
		}
		sc := float64(n)
		if ms.m.Trending {
			sc += 0.5
		}
		mh = append(mh, marketHit{ms, sc})
	}
	sort.SliceStable(mh, func(i, j int) bool {
		if mh[i].score != mh[j].score {
			return mh[i].score > mh[j].score
		}
		return mh[i].ms.m.Volume24h > mh[j].ms.m.Volume24h
	})
	for i := 0; i < len(mh) && i < 20; i++ {
		res.Markets = append(res.Markets, copyMarket(mh[i].ms.m))
	}

	type newsHit struct {
		n     model.NewsItem
		score int
	}
	var nh []newsHit
	for _, n := range s.allNews() { // newest first; the stable sort keeps that order on ties
		if c := countMatches(newsText(n), toks); c > 0 {
			nh = append(nh, newsHit{n, c})
		}
	}
	sort.SliceStable(nh, func(i, j int) bool { return nh[i].score > nh[j].score })
	for i := 0; i < len(nh) && i < 20; i++ {
		res.News = append(res.News, copyNews(nh[i].n))
	}

	type trendHit struct {
		t     model.Trend
		score int
	}
	var th []trendHit
	for _, ts := range s.trends {
		if c := countMatches(normalize(ts.t.Keyword), toks); c > 0 {
			th = append(th, trendHit{ts.t, c})
		}
	}
	sort.SliceStable(th, func(i, j int) bool {
		if th[i].score != th[j].score {
			return th[i].score > th[j].score
		}
		return th[i].t.Score > th[j].t.Score
	})
	for i := 0; i < len(th) && i < 10; i++ {
		res.Trends = append(res.Trends, copyTrend(th[i].t))
	}
	return res
}
