// Package store holds Versus's data in memory: markets and their odds history,
// users and votes, trends and news. Votes are also kept in a file (votes.go).
// Every exported method is safe for concurrent use, returns deep copies, and
// never returns nil slices.
package store

import (
	"context"
	"fmt"
	"math"
	"math/rand"
	"net/http"
	"os"
	"sort"
	"sync"
	"time"

	"versus/internal/model"
	"versus/internal/seed"
)

const (
	// Starting weight spread over a market's outcomes. With 500, one 100-point
	// vote moves an even yes/no question to 58%.
	liquidity        = 500.0
	demoLiquidity    = 5000.0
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
	stakes  []int              // stakes of the most recent votes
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
	userVotes map[string][]model.Vote // userID -> votes, oldest first
	news      map[string][]*report    // sourceID -> items, newest first
	voteSeq   int
	votesFile *os.File           // nil = votes are not kept in a file
	save      func([]byte) error // keeps one more line of votes; nil = votes are not kept

	storyMu sync.Mutex // guards grouped, which readers fill in while holding only mu.RLock
	grouped []story    // all news by story; nil = news changed since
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

// New builds the real store: every question starts at even odds, and votes are
// kept in the file votesPath ("" = in memory only). News only arrives through
// the sources manager (UpsertNews).
func New(now time.Time, votesPath string) (*Store, error) {
	s := newReal(now)
	if votesPath != "" {
		if err := s.openVotes(votesPath); err != nil {
			return nil, err
		}
	}
	s.refresh(now)
	return s, nil
}

// NewSaved builds the real store for a place without files, such as a browser:
// saved holds the lines kept so far, and save keeps one more.
func NewSaved(now time.Time, saved []byte, save func(line []byte) error) *Store {
	s := newReal(now)
	s.replayAll(saved, "the saved votes")
	s.save = save
	s.refresh(now)
	return s
}

func newReal(now time.Time) *Store {
	s := newStore(now)
	for _, m := range seed.Questions() {
		ms := s.addMarket(m, liquidity, now)
		ms.history = []model.PricePoint{{T: ms.m.CreatedAt, P: currentP(ms.m)}}
	}
	return s
}

// refresh brings the 24-hour figures up to date and closes questions that ended.
func (s *Store) refresh(now time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, ms := range s.markets {
		ms.m.Volume24h = 0
		ms.m.Change24h = ms.changeSince(refIndex(ms.m), 24*time.Hour, now)
		ms.closeIfEnded(now)
	}
	for _, votes := range s.userVotes {
		for _, v := range votes {
			if now.Sub(v.CreatedAt) < 24*time.Hour {
				s.markets[v.MarketID].m.Volume24h++
			}
		}
	}
}

func (ms *marketState) closeIfEnded(now time.Time) {
	if ms.m.Status == "open" && !now.Before(ms.m.EndDate) {
		ms.m.Status = "closed"
	}
}

// Run calls refresh every minute until ctx is done.
func (s *Store) Run(ctx context.Context) {
	t := time.NewTicker(time.Minute)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-t.C:
			s.refresh(now.UTC())
		}
	}
}

func newStore(now time.Time) *Store {
	return &Store{
		rng:       rand.New(rand.NewSource(now.UnixNano())),
		markets:   map[string]*marketState{},
		order:     []string{},
		users:     map[string]*model.User{},
		userVotes: map[string][]model.Vote{},
		news:      map[string][]*report{},
	}
}

func (s *Store) addMarket(m model.Market, liquidity float64, now time.Time) *marketState {
	ms := &marketState{m: copyMarket(m)}
	normaliseMarket(&ms.m, now)
	for _, o := range ms.m.Outcomes {
		ms.weights = append(ms.weights, o.Probability*liquidity)
	}
	s.markets[ms.m.ID] = ms
	s.order = append(s.order, ms.m.ID)
	return ms
}

// NewDemo builds a store full of made-up activity: odds history, votes, search
// topics and users. RunSimulator keeps it moving. Nothing in it is saved.
func NewDemo(now time.Time) *Store {
	now = now.UTC()
	s := newStore(now)
	for _, m := range seed.Markets(now) {
		ms := s.addMarket(m, demoLiquidity, now)
		ms.favored = s.rng.Intn(len(ms.weights))
		ms.bias = 0.15 + 0.25*s.rng.Float64()
		s.synthHistory(ms, now)
		ms.m.Change24h = ms.changeSince(refIndex(ms.m), 24*time.Hour, now)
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
// effects (counters, conviction, history, change24h).
func (ms *marketState) applyVote(idx, stake int, now time.Time) {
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
// replaces the old one but keeps its time, unless the headline changed), keeping the
// newest maxNewsPerSource.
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
		n.SourceID = sourceID
		n.PublishedAt = n.PublishedAt.UTC()
		if n.ID == "" {
			n.ID = n.URL
		}
		if n.ID == "" {
			continue
		}
		if i, ok := idx[n.ID]; ok {
			if first := cur[i].PublishedAt; cur[i].Title == n.Title && first.Before(n.PublishedAt) {
				n.PublishedAt = first // undated items arrive stamped "now" on every fetch
			}
			cur[i] = newReport(n)
			continue
		}
		idx[n.ID] = len(cur)
		cur = append(cur, newReport(n))
	}
	sort.SliceStable(cur, func(i, j int) bool { return newer(cur[i], cur[j]) })
	if len(cur) > maxNewsPerSource {
		cur = append([]*report(nil), cur[:maxNewsPerSource]...)
	}
	s.news[sourceID] = cur
	s.grouped = nil
}

// RemoveSourceNews drops every item a source produced.
func (s *Store) RemoveSourceNews(sourceID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.news, sourceID)
	s.grouped = nil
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
	c.AlsoIn = []model.NewsRef{}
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
