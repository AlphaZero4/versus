// Package seed provides deterministic demo data for Versus: prediction
// markets, sample news, search trends and leaderboard users.
//
// Everything here is pure, fictional data. Timestamps are derived from the
// caller's now, and all randomness uses a fixed seed, so two calls with the
// same now return identical values. Every slice is non-nil.
package seed

import (
	"math"
	"strings"
	"time"
)

// seedValue keeps every pseudo-random choice in this package reproducible.
const seedValue = 42

const day = 24 * time.Hour

// authoredOn is the date the content was written for. Market end dates are
// authored as calendar dates (matching the dates in the questions) and
// shifted by now-authoredOn, so the data stays relative to now.
var authoredOn = on(2026, 11, 16)

// on returns midnight UTC of the given calendar date.
func on(y int, m time.Month, d int) time.Time {
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// slug lower-cases s and joins its runs of ASCII letters and digits with "-",
// e.g. "$80K–$120K" -> "80k-120k".
func slug(s string) string {
	var b strings.Builder
	sep := false
	for _, r := range strings.ToLower(s) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			if sep && b.Len() > 0 {
				b.WriteByte('-')
			}
			sep = false
			b.WriteRune(r)
			continue
		}
		sep = true
	}
	return b.String()
}

// round rounds x to the given number of decimal places.
func round(x float64, places int) float64 {
	p := math.Pow(10, float64(places))
	return math.Round(x*p) / p
}

// clone returns a non-nil copy of s, so callers can never mutate seed tables.
func clone(s []string) []string {
	return append(make([]string, 0, len(s)), s...)
}
