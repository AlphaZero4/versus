package store

import (
	"math"
	"sort"
	"strings"
	"time"

	"versus/internal/model"
)

// Signals turns crowd behaviour on every open market into a trading read-out,
// strongest |score| first. category and ticker are optional filters.
func (s *Store) Signals(category, ticker string) []model.Signal {
	now := time.Now().UTC()
	ticker = strings.TrimSpace(ticker)
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]model.Signal, 0, len(s.order))
	for _, id := range s.order {
		ms := s.markets[id]
		m := ms.m
		if m.Status != "open" || len(m.Outcomes) == 0 || !matchCategory(m.Category, category) {
			continue
		}
		if ticker != "" && !hasTicker(m.Tickers, ticker) {
			continue
		}
		idx := refIndex(m)
		o := m.Outcomes[idx]
		ch1 := ms.changeSince(idx, time.Hour, now)
		ch24 := ms.changeSince(idx, 24*time.Hour, now)
		velocity := float64(m.Volume24h) / 24

		conviction := 0.0
		if len(ms.stakes) > 0 {
			sum := 0
			for _, st := range ms.stakes {
				sum += st
			}
			conviction = float64(sum) / float64(len(ms.stakes))
		}

		sentiment := 0.0
		if rel := s.relatedNews(m); len(rel) > 0 {
			for _, n := range rel {
				sentiment += n.Sentiment
			}
			sentiment /= float64(len(rel))
		}

		sign := 0.0
		switch {
		case ch24 > 0:
			sign = 1
		case ch24 < 0:
			sign = -1
		}
		// Votes only. News sentiment is reported but not scored: a cheerful headline does
		// not make an answer likelier ("shutdown begins" is bad news and a YES).
		score := 2.5*ch24 + 4*ch1 + sign*math.Min(15, 3*math.Log1p(velocity))
		score = round(clamp(score, -100, 100), 1)
		dir := "NEUTRAL"
		if score >= 15 {
			dir = "BULLISH"
		} else if score <= -15 {
			dir = "BEARISH"
		}

		out = append(out, model.Signal{
			MarketID:      m.ID,
			Question:      m.Question,
			Category:      m.Category,
			Tickers:       cloneStrings(m.Tickers),
			OutcomeID:     o.ID,
			OutcomeLabel:  o.Label,
			Probability:   o.Probability,
			Votes:         m.TotalVotes,
			Change1h:      ch1,
			Change24h:     ch24,
			VoteVelocity:  round(velocity, 2),
			Conviction:    round(conviction, 1),
			NewsSentiment: round(sentiment, 3),
			Score:         score,
			Direction:     dir,
			UpdatedAt:     now,
		})
	}
	sort.SliceStable(out, func(i, j int) bool { return math.Abs(out[i].Score) > math.Abs(out[j].Score) })
	return out
}
