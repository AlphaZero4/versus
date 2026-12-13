package store

import (
	"context"
	"time"
)

const (
	simInterval    = 2 * time.Second
	sparkRollEvery = 15 // ticks (30s) between sparkline rolls
)

// RunSimulator keeps the demo alive until ctx is done: every 2s, 1-3 random
// open markets get a simulated crowd vote and trend scores jitter.
func (s *Store) RunSimulator(ctx context.Context) {
	t := time.NewTicker(simInterval)
	defer t.Stop()
	for tick := 1; ; tick++ {
		select {
		case <-ctx.Done():
			return
		case now := <-t.C:
			s.simulate(now.UTC(), tick)
		}
	}
}

func (s *Store) simulate(now time.Time, tick int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	open := make([]*marketState, 0, len(s.order))
	for _, id := range s.order {
		if ms := s.markets[id]; ms.m.Status == "open" && len(ms.weights) > 0 {
			open = append(open, ms)
		}
	}
	if len(open) > 0 {
		n := min(1+s.rng.Intn(3), len(open))
		for _, i := range s.rng.Perm(len(open))[:n] {
			ms := open[i]
			ms.applyVote(s.pickOutcome(ms), 5+s.rng.Intn(56), now)
		}
	}
	s.jitterTrends(tick)
}

// pickOutcome: with probability bias the crowd backs its favoured outcome
// (so charts trend), otherwise it follows the current odds. The favourite is
// occasionally re-rolled so trends reverse instead of running to 100%.
func (s *Store) pickOutcome(ms *marketState) int {
	if s.rng.Float64() < 0.01 || ms.m.Outcomes[ms.favored].Probability > 0.92 {
		ms.favored = s.rng.Intn(len(ms.weights))
		ms.bias = 0.15 + 0.25*s.rng.Float64()
	}
	if s.rng.Float64() < ms.bias {
		return ms.favored
	}
	r, acc := s.rng.Float64(), 0.0
	for i, o := range ms.m.Outcomes {
		acc += o.Probability
		if r < acc {
			return i
		}
	}
	return len(ms.m.Outcomes) - 1
}

// jitterTrends nudges scores (mean-reverting), keeps the sparkline's last point
// on the live score and rolls the sparkline every sparkRollEvery ticks.
func (s *Store) jitterTrends(tick int) {
	for _, ts := range s.trends {
		t := &ts.t
		t.Score = round(clamp(t.Score+0.08*(ts.baseScore-t.Score)+0.6*s.rng.NormFloat64(), 1, 100), 1)
		switch {
		case len(t.Sparkline) == 0:
			t.Sparkline = []float64{t.Score}
		case tick%sparkRollEvery == 0:
			t.Sparkline = append(t.Sparkline[1:], t.Score)
		default:
			t.Sparkline[len(t.Sparkline)-1] = t.Score
		}
		if ts.baseScore > 0 {
			t.Change24h = round(ts.baseChange+(t.Score-ts.baseScore)/ts.baseScore*100, 1)
		}
	}
}
