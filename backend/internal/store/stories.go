package store

import (
	"net/url"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	"versus/internal/model"
)

// Two headlines are the same story when they share enough words. Tuned on 2,400
// real headlines from 88 feeds (27 Dec 2026): below this overlap, different
// stories start to match.
const (
	storyWindow = 36 * time.Hour // from the first report
	minShared   = 4              // words in both headlines
	minOverlap  = 0.4            // words in both ÷ words in either
	sureOverlap = 0.8            // practically the same headline
)

// report is a stored news item with what grouping needs, worked out once.
type report struct {
	model.NewsItem
	words []string // distinct headline words
	site  string   // the publisher's website
	key   string   // address without tracking parameters
}

// story is one event as covered by one or more publishers, newest report first.
type story []*report

var (
	reWord     = regexp.MustCompile(`\d+(?:[.,]\d+)*|[\p{L}\p{M}\p{N}]+`)
	reTracking = regexp.MustCompile(`^(utm_.*|at_.*|maca|ex_cid|traffic_source|mod|cmpid|ref)$`)

	// Words that say nothing about which story a headline tells.
	headlineFiller = func() map[string]bool {
		m := map[string]bool{}
		for _, w := range strings.Fields(`a about after all amid an and are as at be before but by can could for from has
			have he her his how in into is it its just may more new no not of on or our out over say said says she than that
			the their they this to up vs was we what when where who why will with would you your`) {
			m[w] = true
		}
		return m
	}()
)

func newReport(n model.NewsItem) *report {
	r := &report{NewsItem: copyNews(n), site: n.Source, key: n.ID}
	if u, err := url.Parse(n.URL); err == nil && u.Host != "" {
		q := u.Query()
		for k := range q {
			if reTracking.MatchString(k) {
				q.Del(k)
			}
		}
		r.site = strings.TrimPrefix(u.Hostname(), "www.")
		r.key = r.site + strings.TrimSuffix(u.Path, "/") + "?" + q.Encode()
	}
	for _, w := range reWord.FindAllString(strings.ToLower(n.Title), -1) {
		if headlineFiller[w] || len(w) == 1 && !isNumber(w) {
			continue
		}
		if len(w) > 4 && strings.HasSuffix(w, "s") && !strings.HasSuffix(w, "ss") {
			w = w[:len(w)-1]
		}
		if !slices.Contains(r.words, w) {
			r.words = append(r.words, w)
		}
	}
	return r
}

func isNumber(w string) bool { return w[0] >= '0' && w[0] <= '9' }

// groupStories merges reports with the same address, and reports from different
// sites with much the same headline. Without this, one event covered by ten
// publishers would count ten times in the sentiment.
func groupStories(rs []*report) []story {
	sort.SliceStable(rs, func(i, j int) bool { return rs[i].PublishedAt.Before(rs[j].PublishedAt) })
	var out []story
	in := make([]int, len(rs))   // report -> its story
	byKey := map[string]int{}    // address -> story
	byWord := map[string][]int{} // word -> reports that use it, oldest first
	for n, r := range rs {
		at, found := byKey[r.key]
		if !found {
			shared := map[int]int{}
			for _, w := range r.words {
				for i := len(byWord[w]) - 1; i >= 0; i-- {
					m := byWord[w][i]
					if r.PublishedAt.Sub(rs[m].PublishedAt) > storyWindow {
						break
					}
					shared[m]++
				}
			}
			best := 0.0
			for m, c := range shared {
				o := overlap(r, rs[m], c)
				if o == 0 || r.PublishedAt.Sub(out[in[m]][0].PublishedAt) > storyWindow {
					continue
				}
				if o > best || o == best && in[m] < at {
					best, at, found = o, in[m], true
				}
			}
		}
		if !found {
			at = len(out)
			out = append(out, nil)
		}
		out[at] = append(out[at], r)
		in[n], byKey[r.key] = at, at
		for _, w := range r.words {
			byWord[w] = append(byWord[w], n)
		}
	}
	for _, st := range out {
		slices.Reverse(st)
	}
	return out
}

// overlap is how alike two headlines are (0..1); 0 = not the same story.
func overlap(a, b *report, shared int) float64 {
	o := float64(shared) / float64(len(a.words)+len(b.words)-shared)
	if shared < minShared || o < minOverlap || a.site == b.site {
		return 0
	}
	if o < sureOverlap {
		swapped := len(a.words)-shared == 1 && len(b.words)-shared == 1 // "Bank of England holds …" and "Bank of Japan holds …"
		opposite := a.Sentiment*b.Sentiment < 0                         // "oil rises …" and "oil falls …"
		if swapped || opposite {
			return 0
		}
	}
	aNum, bNum := slices.ContainsFunc(a.words, isNumber), slices.ContainsFunc(b.words, isNumber)
	if aNum && bNum && !slices.ContainsFunc(a.words, func(w string) bool { return isNumber(w) && slices.Contains(b.words, w) }) {
		return 0 // "rupee at 92.71" and "rupee at 92.80"
	}
	return o
}

// stories groups all news. The caller holds mu; the result is shared, so it must not be changed.
func (s *Store) stories() []story {
	s.storyMu.Lock()
	defer s.storyMu.Unlock()
	if s.grouped == nil {
		all := []*report{}
		for _, rs := range s.news {
			all = append(all, rs...)
		}
		sort.Slice(all, func(i, j int) bool { return all[i].ID < all[j].ID }) // same result whatever the map order
		s.grouped = append([]story{}, groupStories(all)...)
	}
	return s.grouped
}

// hit is the report that stands for its story in a list.
type hit struct {
	*report
	story story
	score int
}

// newsHits returns each story's best report by score (0 = leave out; the newest
// wins a tie), newest first.
func (s *Store) newsHits(score func(*report) int) []hit {
	out := []hit{}
	for _, st := range s.stories() {
		best := hit{story: st}
		for _, r := range st {
			if c := score(r); c > best.score {
				best.report, best.score = r, c
			}
		}
		if best.score > 0 {
			out = append(out, best)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return newer(out[i].report, out[j].report) })
	return out
}

// items copies the first limit hits and lists the other publishers of each story, first report first.
func items(hits []hit, limit int) []model.NewsItem {
	out := make([]model.NewsItem, 0, min(limit, len(hits)))
	for _, h := range hits[:min(limit, len(hits))] {
		n := copyNews(h.NewsItem)
		sites := map[string]bool{h.site: true}
		for i := len(h.story) - 1; i >= 0; i-- {
			if r := h.story[i]; !sites[r.site] {
				sites[r.site] = true
				n.AlsoIn = append(n.AlsoIn, model.NewsRef{Source: r.Source, URL: r.URL, PublishedAt: r.PublishedAt})
			}
		}
		out = append(out, n)
	}
	return out
}

func newer(a, b *report) bool {
	if !a.PublishedAt.Equal(b.PublishedAt) {
		return a.PublishedAt.After(b.PublishedAt)
	}
	return a.ID < b.ID
}
