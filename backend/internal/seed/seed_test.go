package seed

import (
	"math"
	"reflect"
	"strings"
	"testing"
	"time"
)

var testNow = time.Date(2026, 11, 16, 15, 4, 5, 0, time.UTC)

var categories = []string{"Politics", "Crypto", "Economy", "Stocks", "Tech", "Sports", "World", "Culture"}

func isCategory(c string) bool {
	for _, k := range categories {
		if c == k {
			return true
		}
	}
	return false
}

func marketIDs() map[string]bool {
	ids := map[string]bool{}
	for _, m := range Markets(testNow) {
		ids[m.ID] = true
	}
	return ids
}

func TestMarkets(t *testing.T) {
	ms := Markets(testNow)
	if ms == nil || len(ms) != 30 {
		t.Fatalf("want 30 markets, got %d", len(ms))
	}
	seen := map[string]bool{}
	perCat := map[string]int{}
	binary, trending := 0, 0
	for _, m := range ms {
		if m.ID == "" || m.ID != slug(m.ID) {
			t.Errorf("%q: id is not a kebab slug", m.ID)
		}
		if seen[m.ID] {
			t.Errorf("duplicate market id %q", m.ID)
		}
		seen[m.ID] = true
		perCat[m.Category]++
		if !isCategory(m.Category) {
			t.Errorf("%s: unknown category %q", m.ID, m.Category)
		}
		if m.Tags == nil || m.Outcomes == nil || m.Tickers == nil {
			t.Errorf("%s: nil slice (tags=%v outcomes=%v tickers=%v)", m.ID, m.Tags == nil, m.Outcomes == nil, m.Tickers == nil)
		}
		if m.Question == "" || m.Description == "" || m.Icon == "" {
			t.Errorf("%s: empty question, description or icon", m.ID)
		}
		if n := len(m.Tags); n < 2 || n > 5 {
			t.Errorf("%s: want 2-5 tags, got %d", m.ID, n)
		}
		for _, tag := range m.Tags {
			if tag == "" || tag != strings.ToLower(tag) {
				t.Errorf("%s: tag %q must be non-empty lowercase", m.ID, tag)
			}
		}

		sum, votes := 0.0, 0
		for _, o := range m.Outcomes {
			if o.Probability <= 0 || o.Probability >= 1 {
				t.Errorf("%s/%s: probability %v out of (0,1)", m.ID, o.ID, o.Probability)
			}
			sum += o.Probability
			votes += o.Votes
		}
		if math.Abs(sum-1) > 0.001 {
			t.Errorf("%s: probabilities sum to %v", m.ID, sum)
		}
		if votes != m.TotalVotes {
			t.Errorf("%s: outcome votes sum to %d, want %d", m.ID, votes, m.TotalVotes)
		}
		if m.TotalVotes < 1500 || m.TotalVotes > 250000 {
			t.Errorf("%s: totalVotes %d out of range", m.ID, m.TotalVotes)
		}
		if r := float64(m.Volume24h) / float64(m.TotalVotes); r < 0.02 || r > 0.15 {
			t.Errorf("%s: volume24h is %.3f of total, want 0.02-0.15", m.ID, r)
		}

		switch m.Type {
		case "binary":
			binary++
			o := m.Outcomes
			if len(o) != 2 || o[0].ID != "yes" || o[0].Label != "Yes" || o[1].ID != "no" || o[1].Label != "No" {
				t.Errorf("%s: binary outcomes must be exactly [yes/Yes, no/No], got %+v", m.ID, o)
			}
		case "multi":
			if n := len(m.Outcomes); n < 3 || n > 6 {
				t.Errorf("%s: multi market wants 3-6 outcomes, got %d", m.ID, n)
			}
			ids := map[string]bool{}
			for _, o := range m.Outcomes {
				if o.ID == "" || o.ID != slug(o.Label) || ids[o.ID] {
					t.Errorf("%s: bad or duplicate outcome id %q for label %q", m.ID, o.ID, o.Label)
				}
				ids[o.ID] = true
			}
		default:
			t.Errorf("%s: unknown type %q", m.ID, m.Type)
		}

		if m.Trending {
			trending++
		}
		if m.Status != "open" || m.ResolvedOutcomeID != "" || m.Change24h != 0 {
			t.Errorf("%s: want open/unresolved with change24h 0", m.ID)
		}
		if d := m.EndDate.Sub(testNow); d < 3*day || d > 420*day {
			t.Errorf("%s: endDate is %v after now, want 3d-420d", m.ID, d)
		}
		if d := testNow.Sub(m.CreatedAt); d < 2*day || d > 90*day {
			t.Errorf("%s: createdAt is %v before now, want 2d-90d", m.ID, d)
		}
	}
	for _, c := range categories {
		if perCat[c] < 3 {
			t.Errorf("category %s has %d markets, want >= 3", c, perCat[c])
		}
	}
	if binary < 18 || binary > 24 {
		t.Errorf("want ~70%% binary markets, got %d of %d", binary, len(ms))
	}
	if trending < 6 || trending > 10 {
		t.Errorf("want ~8 trending markets, got %d", trending)
	}
}

func TestNews(t *testing.T) {
	ids := marketIDs()
	items := News(testNow)
	if items == nil || len(items) != 40 {
		t.Fatalf("want 40 news items, got %d", len(items))
	}
	seen := map[string]bool{}
	covered := map[string]bool{}
	for i, n := range items {
		slugPart := strings.TrimPrefix(n.ID, "sample-")
		if !strings.HasPrefix(n.ID, "sample-") || slugPart != slug(slugPart) || seen[n.ID] {
			t.Errorf("bad or duplicate news id %q", n.ID)
		}
		seen[n.ID] = true
		if n.SourceID != "sample" || n.Source == "" || n.Title == "" || n.Summary == "" {
			t.Errorf("%s: missing sourceId/source/title/summary", n.ID)
		}
		if n.URL != "https://example.com/news/"+slugPart {
			t.Errorf("%s: unexpected url %q", n.ID, n.URL)
		}
		if !isCategory(n.Category) {
			t.Errorf("%s: unknown category %q", n.ID, n.Category)
		}
		if n.Tickers == nil || n.RelatedMarketIDs == nil {
			t.Errorf("%s: nil slice", n.ID)
		}
		if k := len(n.RelatedMarketIDs); k < 1 || k > 3 {
			t.Errorf("%s: want 1-3 related markets, got %d", n.ID, k)
		}
		for _, id := range n.RelatedMarketIDs {
			if !ids[id] {
				t.Errorf("%s: related market %q does not exist", n.ID, id)
			}
			covered[id] = true
		}
		if age := testNow.Sub(n.PublishedAt); age < time.Minute || age > 48*time.Hour {
			t.Errorf("%s: publishedAt %v before now, want 1m-48h", n.ID, age)
		}
		if n.Sentiment < -1 || n.Sentiment > 1 {
			t.Errorf("%s: sentiment %v out of range", n.ID, n.Sentiment)
		}
		if i > 0 && n.PublishedAt.After(items[i-1].PublishedAt) {
			t.Errorf("%s: news not sorted newest first", n.ID)
		}
	}
	for id := range ids {
		if !covered[id] {
			t.Errorf("market %q has no related news item", id)
		}
	}
}

func TestTrends(t *testing.T) {
	ids := marketIDs()
	trends := Trends(testNow)
	if trends == nil || len(trends) != 16 {
		t.Fatalf("want 16 trends, got %d", len(trends))
	}
	seen := map[string]bool{}
	for _, tr := range trends {
		if tr.ID == "" || tr.ID != slug(tr.Keyword) || seen[tr.ID] {
			t.Errorf("bad or duplicate trend id %q", tr.ID)
		}
		seen[tr.ID] = true
		if !isCategory(tr.Category) {
			t.Errorf("%s: unknown category %q", tr.ID, tr.Category)
		}
		if tr.Sparkline == nil || tr.RelatedMarketIDs == nil {
			t.Fatalf("%s: nil slice", tr.ID)
		}
		if len(tr.RelatedMarketIDs) == 0 {
			t.Errorf("%s: no related markets", tr.ID)
		}
		for _, id := range tr.RelatedMarketIDs {
			if !ids[id] {
				t.Errorf("%s: related market %q does not exist", tr.ID, id)
			}
		}
		if tr.Score < 20 || tr.Score > 100 {
			t.Errorf("%s: score %v out of 20-100", tr.ID, tr.Score)
		}
		if tr.Change24h < -40 || tr.Change24h > 250 {
			t.Errorf("%s: change24h %v out of -40..250", tr.ID, tr.Change24h)
		}
		if len(tr.Sparkline) != 24 {
			t.Fatalf("%s: want 24 sparkline points, got %d", tr.ID, len(tr.Sparkline))
		}
		for _, p := range tr.Sparkline {
			if p < 0 || p > 100 {
				t.Errorf("%s: sparkline point %v out of 0-100", tr.ID, p)
			}
		}
		first, last := tr.Sparkline[0], tr.Sparkline[23]
		if math.Abs(last-tr.Score) > 0.05 {
			t.Errorf("%s: sparkline ends at %v, want score %v", tr.ID, last, tr.Score)
		}
		if got := (last/first - 1) * 100; math.Abs(got-tr.Change24h) > 2 {
			t.Errorf("%s: sparkline implies %.1f%% change, want %.1f%%", tr.ID, got, tr.Change24h)
		}
	}
}

func TestUsers(t *testing.T) {
	us := Users()
	if us == nil || len(us) != 15 {
		t.Fatalf("want 15 users, got %d", len(us))
	}
	seen := map[string]bool{}
	for i, u := range us {
		if u.DisplayName == "" || u.ID != "u-"+u.DisplayName || seen[u.ID] {
			t.Errorf("bad or duplicate user %+v", u)
		}
		seen[u.ID] = true
		if u.Points < 1500 || u.Points > 25000 || u.VotesCount < 40 || u.VotesCount > 2000 || u.Accuracy < 0.52 || u.Accuracy > 0.81 {
			t.Errorf("%s: stats out of range: %+v", u.ID, u)
		}
		if i > 0 && u.Points > us[i-1].Points {
			t.Errorf("%s: users not sorted by points", u.ID)
		}
	}
}

func TestDeterministicAndRelativeToNow(t *testing.T) {
	if !reflect.DeepEqual(Markets(testNow), Markets(testNow)) {
		t.Error("Markets is not deterministic")
	}
	if !reflect.DeepEqual(News(testNow), News(testNow)) {
		t.Error("News is not deterministic")
	}
	if !reflect.DeepEqual(Trends(testNow), Trends(testNow)) {
		t.Error("Trends is not deterministic")
	}

	later := testNow.Add(72 * time.Hour)
	a, b := Markets(testNow), Markets(later)
	for i := range a {
		if !b[i].EndDate.Equal(a[i].EndDate.Add(72*time.Hour)) || !b[i].CreatedAt.Equal(a[i].CreatedAt.Add(72*time.Hour)) {
			t.Fatalf("%s: times are not relative to now", a[i].ID)
		}
	}
	na, nb := News(testNow), News(later)
	for i := range na {
		if !nb[i].PublishedAt.Equal(na[i].PublishedAt.Add(72 * time.Hour)) {
			t.Fatalf("%s: publishedAt is not relative to now", na[i].ID)
		}
	}
}

func TestReturnedSlicesAreCopies(t *testing.T) {
	m := Markets(testNow)
	m[0].Tags[0], m[0].Tickers = "mutated", nil
	if again := Markets(testNow); again[0].Tags[0] == "mutated" || again[0].Tickers == nil {
		t.Error("mutating a returned market leaked into the seed table")
	}
	n := News(testNow)
	n[0].RelatedMarketIDs[0] = "mutated"
	if News(testNow)[0].RelatedMarketIDs[0] == "mutated" {
		t.Error("mutating a returned news item leaked into the seed table")
	}
}
