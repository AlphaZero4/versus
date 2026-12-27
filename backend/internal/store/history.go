package store

import (
	"math"
	"net/http"
	"sort"
	"time"

	"versus/internal/model"
)

const (
	coalesceWindow  = 60 * time.Second
	maxSeriesPoints = 200
)

// synthHistory fabricates 30 days of hourly odds: per-outcome mean-reverting
// random walks in log-weight space, bridged so the series ends exactly at the
// current odds (and, when seeded, the reference outcome passes through its
// 24h-ago value), then normalised so every point sums to 1.
func (s *Store) synthHistory(ms *marketState, now time.Time) {
	n := len(ms.m.Outcomes)
	cur := make([]float64, n)
	for i, o := range ms.m.Outcomes {
		cur[i] = math.Max(o.Probability, 1e-4)
	}
	raw := make([][]float64, n)
	for i := range raw {
		end := math.Log(cur[i])
		start := end + 0.5*s.rng.NormFloat64()
		x := start
		series := make([]float64, historyHours+1)
		for t := range series {
			series[t] = x
			mean := start + (end-start)*float64(t)/historyHours
			x += 0.05*(mean-x) + 0.03*s.rng.NormFloat64()
		}
		raw[i] = series
	}

	k := historyHours - 24  // index of the point 24h ago
	a := make([]float64, n) // bridge offset at k
	b := make([]float64, n) // bridge offset at the end
	for i := range raw {
		b[i] = math.Log(cur[i]) - raw[i][historyHours]
		a[i] = b[i]
	}
	// Only pin the 24h-ago point when the seed specifies a change; otherwise
	// the walk itself decides Change24h.
	if ref := refIndex(ms.m); n >= 2 && ms.m.Change24h != 0 {
		target := clamp(ms.m.Outcomes[ref].Probability-ms.m.Change24h/100, 0.02, 0.98)
		others := 0.0
		for j := range raw {
			if j != ref {
				others += math.Exp(raw[j][k] + a[j])
			}
		}
		a[ref] = math.Log(target*others/(1-target)) - raw[ref][k]
	}

	ms.history = make([]model.PricePoint, 0, historyHours+64)
	w := make([]float64, n)
	for t := 0; t <= historyHours; t++ {
		sum := 0.0
		for i := range raw {
			off := a[i] * float64(t) / float64(k)
			if t > k {
				off = a[i] + (b[i]-a[i])*float64(t-k)/24
			}
			w[i] = math.Exp(raw[i][t] + off)
			sum += w[i]
		}
		p := make(map[string]float64, n)
		for i, o := range ms.m.Outcomes {
			p[o.ID] = round(w[i]/sum, 4)
		}
		ms.history = append(ms.history, model.PricePoint{T: now.Add(-time.Duration(historyHours-t) * time.Hour), P: p})
	}
	ms.history[historyHours].P = currentP(ms.m) // end exactly at the current odds
}

// appendHistory records the current odds, coalescing into the last point when
// it is less than a minute old.
func (ms *marketState) appendHistory(now time.Time) {
	p := currentP(ms.m)
	if n := len(ms.history); n > 0 && now.Sub(ms.history[n-1].T) < coalesceWindow {
		ms.history[n-1].P = p
		return
	}
	ms.history = append(ms.history, model.PricePoint{T: now, P: p})
	if len(ms.history) > maxHistoryPoints {
		ms.history = append([]model.PricePoint(nil), ms.history[len(ms.history)-maxHistoryPoints:]...)
	}
}

// changeSince is outcome idx's probability now minus d ago, in percentage points.
func (ms *marketState) changeSince(idx int, d time.Duration, now time.Time) float64 {
	if len(ms.history) == 0 || idx < 0 || idx >= len(ms.m.Outcomes) {
		return 0
	}
	cutoff := now.Add(-d)
	i := sort.Search(len(ms.history), func(i int) bool { return ms.history[i].T.After(cutoff) })
	if i > 0 {
		i--
	}
	o := ms.m.Outcomes[idx]
	return round((o.Probability-ms.history[i].P[o.ID])*100, 2)
}

// History returns a market's odds for range 1d | 1w (default) | 1m | all,
// downsampled to at most 200 points.
func (s *Store) History(id, rng string) ([]model.PricePoint, error) {
	var d time.Duration
	switch rng {
	case "1d":
		d = 24 * time.Hour
	case "", "1w":
		d = 7 * 24 * time.Hour
	case "1m":
		d = 30 * 24 * time.Hour
	case "all":
	default:
		return nil, errorf(http.StatusBadRequest, "invalid range %q (use 1d, 1w, 1m or all)", rng)
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	ms, ok := s.markets[id]
	if !ok {
		return nil, notFound(id)
	}
	pts := ms.history
	if d > 0 {
		cutoff := time.Now().UTC().Add(-d)
		first := sort.Search(len(pts), func(i int) bool { return !pts[i].T.Before(cutoff) })
		if first > 0 { // the odds that held when the range begins, or a quiet week would show nothing
			start := model.PricePoint{T: cutoff, P: pts[first-1].P}
			pts = append([]model.PricePoint{start}, pts[first:]...)
		}
	}
	return downsample(pts, maxSeriesPoints), nil
}

func downsample(pts []model.PricePoint, limit int) []model.PricePoint {
	if len(pts) <= limit {
		out := make([]model.PricePoint, len(pts))
		for i, p := range pts {
			out[i] = copyPoint(p)
		}
		return out
	}
	out := make([]model.PricePoint, 0, limit)
	step := float64(len(pts)-1) / float64(limit-1)
	for i := 0; i < limit; i++ {
		out = append(out, copyPoint(pts[int(math.Round(float64(i)*step))]))
	}
	return out
}

func outcomeIndex(m model.Market, id string) int {
	for i, o := range m.Outcomes {
		if o.ID == id {
			return i
		}
	}
	return -1
}

// refIndex is the outcome a market's headline numbers follow: "yes" for
// binary markets, the leading outcome otherwise.
func refIndex(m model.Market) int {
	if m.Type == "binary" {
		if i := outcomeIndex(m, "yes"); i >= 0 {
			return i
		}
	}
	best := 0
	for i, o := range m.Outcomes {
		if o.Probability > m.Outcomes[best].Probability {
			best = i
		}
	}
	return best
}

func currentP(m model.Market) map[string]float64 {
	p := make(map[string]float64, len(m.Outcomes))
	for _, o := range m.Outcomes {
		p[o.ID] = o.Probability
	}
	return p
}
