package seed

import (
	"math"
	"math/rand"
	"time"

	"versus/internal/model"
)

// trendSpec is the authoring form of a search trend; change is the 24h % move.
type trendSpec struct {
	keyword, category string
	score, change     float64
	markets           []string
}

// Trends returns 16 trending search topics. Each sparkline has 24 hourly
// points that end at Score and start at Score/(1+Change24h/100). Trends carry
// no timestamps, so now is unused; it keeps the API uniform.
func Trends(now time.Time) []model.Trend {
	rng := rand.New(rand.NewSource(seedValue))
	out := make([]model.Trend, 0, len(trendSpecs))
	for _, s := range trendSpecs {
		out = append(out, model.Trend{
			ID:               slug(s.keyword),
			Keyword:          s.keyword,
			Category:         s.category,
			Score:            s.score,
			Change24h:        s.change,
			Sparkline:        sparkline(rng, s.score, s.change),
			RelatedMarketIDs: clone(s.markets),
		})
	}
	return out
}

// sparkline eases from the starting level to score, with deterministic
// jitter on the interior points only so the endpoints match Change24h.
func sparkline(rng *rand.Rand, score, change float64) []float64 {
	start := score / (1 + change/100)
	amp := 0.04 * math.Max(start, score)
	pts := make([]float64, 24)
	for i := range pts {
		f := float64(i) / float64(len(pts)-1)
		v := start + (score-start)*f*f
		if i > 0 && i < len(pts)-1 {
			v += (2*rng.Float64() - 1) * amp
		}
		pts[i] = round(math.Min(100, math.Max(1, v)), 1)
	}
	return pts
}

var trendSpecs = []trendSpec{
	{"bitcoin etf flows", "Crypto", 92, 64, []string{"btc-150k-dec-2026", "btc-range-mar-2027"}},
	{"fed december", "Economy", 88, 142, []string{"fed-cut-dec-2026", "fed-cuts-h1-2027"}},
	{"super bowl odds", "Sports", 84, 38, []string{"superbowl-lxi-winner"}},
	{"government shutdown", "Politics", 79, 96, []string{"shutdown-before-feb-2027"}},
	{"best ai model", "Tech", 74, 55, []string{"top-ai-lab-mar-2027", "federal-ai-law-2027"}},
	{"starship", "Tech", 71, 215, []string{"starship-prop-transfer-2027"}},
	{"game awards 2026", "Culture", 69, 178, []string{"tga-2026-goty-publisher"}},
	{"nvidia earnings", "Stocks", 66, 27, []string{"nvda-beat-feb-2027", "largest-company-jun-2027"}},
	{"ethereum price", "Crypto", 61, -8, []string{"eth-5k-mar-2027"}},
	{"cpi inflation", "Economy", 57, -18, []string{"cpi-below-2-5-feb-2027", "fed-cuts-h1-2027"}},
	{"premier league title", "Sports", 53, 21, []string{"arsenal-epl-2027"}},
	{"stablecoin supply", "Crypto", 48, 12, []string{"stablecoin-400b-2027"}},
	{"unemployment rate", "Economy", 45, -12, []string{"unemployment-5pct-2027", "fed-cuts-h1-2027"}},
	{"opec cut", "World", 42, -22, []string{"opec-cut-q1-2027", "china-gdp-target-2027"}},
	{"vix", "Stocks", 38, -35, []string{"vix-30-q1-2027", "spx-record-dec-2026"}},
	{"dma fine", "World", 29, 44, []string{"eu-dma-fine-2027", "largest-company-jun-2027"}},
}
