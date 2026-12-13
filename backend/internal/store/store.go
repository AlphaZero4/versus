// Package store is Versus's in-memory database: markets and their odds
// history, users and votes, trends and news. Every exported method is safe for
// concurrent use, returns deep copies, and never returns nil slices.
package store

import (
	"fmt"
	"math"
	"math/rand"
	"net/http"
	"sort"
	"sync"
	"time"

	"versus/internal/model"
	"versus/internal/seed"
)

const (
	liquidity        = 5000.0 // initial liquidity weight spread over a market's outcomes
	maxNewsPerSource = 300
	maxRecentStakes  = 50
	historyHours     = 30 * 24
	maxHistoryPoints = 20000
)

// Error is a store error carrying the HTTP status the API should answer with.
type Error struct {
	Status int
	Msg    string
}

func (e *Error) Error() string { return e.Msg }

func errorf(status int, format string, args ...any) *Error {
	return &Error{Status: status, Msg: fmt.Sprintf(format, args...)}
}

func notFound(id string) *Error {
	return errorf(http.StatusNotFound, "market %q not found", id)
}

type marketState struct {
	m       model.Market
	weights []float64          // liquidity weight per outcome; p_i = w_i / Σw
	history []model.PricePoint // ascending by T
	stakes  []int              // stakes of the most recent votes (simulated + real)
	favored int                // simulator: outcome the crowd currently leans to
	bias    float64            // simulator: chance a simulated vote goes to favored
}

type trendState struct {
	t          model.Trend
	baseScore  float64
	baseChange float64
}

// Store holds all state in memory behind one RWMutex.
type Store struct {
	mu        sync.RWMutex
	rng       *rand.Rand // only used under the write lock (or before New returns)
	markets   map[string]*marketState
	order     []string // market ids in seed order
	trends    []*trendState
	users     map[string]*model.User
	userVotes map[string][]model.Vote     // userID -> votes, oldest first
	news      map[string][]model.NewsItem // sourceID -> items, newest first
	voteSeq   int
}

var _ model.NewsSink = (*Store)(nil)

// Stats is a small summary used by the health endpoint.
type Stats struct {
	Markets     int `json:"markets"`
	OpenMarkets int `json:"openMarkets"`
	News        int `json:"news"`
	Trends      int `json:"trends"`
	Users       int `json:"users"`
}

// New builds a store seeded with the demo markets, trends and users. It starts
// with no news: news only arrives through the sources manager (UpsertNews).
func New(now time.Time) *Store {
	now = now.UTC()
	s := &Store{
		rng:       rand.New(rand.NewSource(now.UnixNano())),
		markets:   map[string]*marketState{},
		order:     []string{},
		users:     map[string]*model.User{},
		userVotes: map[string][]model.Vote{},
		news:      map[string][]model.NewsItem{},
	}
	for _, m := range seed.Markets(now) {
		if m.ID == "" || len(m.Outcomes) == 0 || s.markets[m.ID] != nil {
			continue
		}
		ms := &marketState{m: copyMarket(m)}
		normaliseMarket(&ms.m, now)
		ms.weights = make([]float64, len(ms.m.Outcomes))
		for i, o := range ms.m.Outcomes {
			ms.weights[i] = o.Probability * liquidity
		}
		ms.favored = s.rng.Intn(len(ms.weights))
		ms.bias = 0.15 + 0.25*s.rng.Float64()
		s.synthHistory(ms, now)
		ms.m.Change24h = ms.changeSince(refIndex(ms.m), 24*time.Hour, now)
		s.markets[ms.m.ID] = ms
		s.order = append(s.order, ms.m.ID)
	}
	for _, t := range seed.Trends(now) {
		tc := copyTrend(t)
		if len(tc.Sparkline) == 0 {
			tc.Sparkline = make([]float64, 24)
			for i := range tc.Sparkline {
				tc.Sparkline[i] = tc.Score
			}
		}
		s.trends = append(s.trends, &trendState{t: tc, baseScore: tc.Score, baseChange: tc.Change24h})
	}
	for _, u := range seed.Users() {
		if u.ID == "" {
			continue
		}
		uc := u
		s.users[u.ID] = &uc
	}
	return s
}

// normaliseMarket makes seed data safe to use: probabilities sum to 1 and
// type/status/createdAt are filled in.
func normaliseMarket(m *model.Market, now time.Time) {
	sum := 0.0
	for _, o := range m.Outcomes {
		sum += math.Max(o.Probability, 0)
	}
	for i := range m.Outcomes {
		p := 1 / float64(len(m.Outcomes))
		if sum > 0 {
			p = math.Max(m.Outcomes[i].Probability, 0) / sum
		}
		m.Outcomes[i].Probability = round(p, 4)
	}
	if m.Type == "" {
		m.Type = "multi"
		if len(m.Outcomes) == 2 && outcomeIndex(*m, "yes") >= 0 {
			m.Type = "binary"
		}
	}
	if m.Status == "" {
		m.Status = "open"
	}
	if m.CreatedAt.IsZero() {
		m.CreatedAt = now.Add(-historyHours * time.Hour)
	}
}

// recompute derives outcome probabilities from the liquidity weights.
func (ms *marketState) recompute() {
	sum := 0.0
	for _, w := range ms.weights {
		sum += w
	}
	for i := range ms.m.Outcomes {
		p := 1 / float64(len(ms.weights))
		if sum > 0 {
			p = ms.weights[i] / sum
		}
		ms.m.Outcomes[i].Probability = round(p, 4)
	}
}

// applyVote adds stake to an outcome's liquidity weight and records the side
// effects (counters, conviction, history, change24h). It returns the outcome's
// probability just before the vote.
func (ms *marketState) applyVote(idx, stake int, now time.Time) float64 {
	before := ms.m.Outcomes[idx].Probability
	ms.weights[idx] += float64(stake)
	ms.recompute()
	ms.m.Outcomes[idx].Votes++
	ms.m.TotalVotes++
	ms.m.Volume24h++
	ms.stakes = append(ms.stakes, stake)
	if len(ms.stakes) > maxRecentStakes {
		ms.stakes = ms.stakes[len(ms.stakes)-maxRecentStakes:]
	}
	ms.appendHistory(now)
	ms.m.Change24h = ms.changeSince(refIndex(ms.m), 24*time.Hour, now)
	return before
}

// Market returns one market.
func (s *Store) Market(id string) (model.Market, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	ms, ok := s.markets[id]
	if !ok {
		return model.Market{}, notFound(id)
	}
	return copyMarket(ms.m), nil
}

// Stats summarises the store's contents.
func (s *Store) Stats() Stats {
	s.mu.RLock()
	defer s.mu.RUnlock()
	st := Stats{Markets: len(s.order), Trends: len(s.trends), Users: len(s.users)}
	for _, id := range s.order {
		if s.markets[id].m.Status == "open" {
			st.OpenMarkets++
		}
	}
	for _, items := range s.news {
		st.News += len(items)
	}
	return st
}

// ---------- model.NewsSink ----------

// UpsertNews stores items for a source, deduplicated by item ID (a newer copy
// replaces the old one), keeping the newest maxNewsPerSource items.
func (s *Store) UpsertNews(sourceID string, items []model.NewsItem) {
	if sourceID == "" || len(items) == 0 {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	cur := s.news[sourceID]
	idx := make(map[string]int, len(cur)+len(items))
	for i, n := range cur {
		idx[n.ID] = i
	}
	for _, n := range items {
		c := copyNews(n)
		c.SourceID = sourceID
		c.PublishedAt = c.PublishedAt.UTC()
		if c.ID == "" {
			c.ID = c.URL
		}
		if c.ID == "" {
			continue
		}
		if i, ok := idx[c.ID]; ok {
			cur[i] = c
			continue
		}
		idx[c.ID] = len(cur)
		cur = append(cur, c)
	}
	sortNews(cur)
	if len(cur) > maxNewsPerSource {
		cur = append([]model.NewsItem(nil), cur[:maxNewsPerSource]...)
	}
	s.news[sourceID] = cur
}

// RemoveSourceNews drops every item a source produced.
func (s *Store) RemoveSourceNews(sourceID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.news, sourceID)
}

// SourceNewsCount reports how many items a source currently has stored.
func (s *Store) SourceNewsCount(sourceID string) int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return len(s.news[sourceID])
}

// MarketsSnapshot returns copies of every market (used to link news to markets).
func (s *Store) MarketsSnapshot() []model.Market {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]model.Market, 0, len(s.order))
	for _, id := range s.order {
		out = append(out, copyMarket(s.markets[id].m))
	}
	return out
}

// allNews merges every source's items (deduplicated by ID), newest first.
// The items share slices with the store: copy before handing them out.
func (s *Store) allNews() []model.NewsItem {
	total := 0
	for _, items := range s.news {
		total += len(items)
	}
	out := make([]model.NewsItem, 0, total)
	seen := make(map[string]bool, total)
	for _, items := range s.news {
		for _, n := range items {
			if seen[n.ID] {
				continue
			}
			seen[n.ID] = true
			out = append(out, n)
		}
	}
	sortNews(out)
	return out
}

func sortNews(items []model.NewsItem) {
	sort.SliceStable(items, func(i, j int) bool {
		if !items[i].PublishedAt.Equal(items[j].PublishedAt) {
			return items[i].PublishedAt.After(items[j].PublishedAt)
		}
		return items[i].ID < items[j].ID
	})
}

// ---------- copy & math helpers ----------

func cloneStrings(in []string) []string {
	out := make([]string, len(in))
	copy(out, in)
	return out
}

func copyMarket(m model.Market) model.Market {
	c := m
	c.Tags = cloneStrings(m.Tags)
	c.Tickers = cloneStrings(m.Tickers)
	c.Outcomes = make([]model.Outcome, len(m.Outcomes))
	copy(c.Outcomes, m.Outcomes)
	return c
}

func copyNews(n model.NewsItem) model.NewsItem {
	c := n
	c.Tickers = cloneStrings(n.Tickers)
	c.RelatedMarketIDs = cloneStrings(n.RelatedMarketIDs)
	return c
}

func copyTrend(t model.Trend) model.Trend {
	c := t
	c.Sparkline = make([]float64, len(t.Sparkline))
	copy(c.Sparkline, t.Sparkline)
	c.RelatedMarketIDs = cloneStrings(t.RelatedMarketIDs)
	return c
}

func copyPoint(p model.PricePoint) model.PricePoint {
	c := model.PricePoint{T: p.T, P: make(map[string]float64, len(p.P))}
	for k, v := range p.P {
		c.P[k] = v
	}
	return c
}

func round(x float64, digits int) float64 {
	f := math.Pow(10, float64(digits))
	return math.Round(x*f) / f
}

func clamp(x, lo, hi float64) float64 { return math.Max(lo, math.Min(hi, x)) }
