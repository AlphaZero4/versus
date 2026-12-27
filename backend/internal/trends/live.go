package trends

import (
	"context"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"log"
	"math"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"versus/internal/sources"
)

const (
	liveTTL    = 10 * time.Minute
	liveWindow = 24 * time.Hour // topics older than this are dropped

	minCoolOff = 15 * time.Minute // Google blocks an address that asks too often
	maxCoolOff = 2 * time.Hour
)

// limitedError means Google told us to slow down; nothing is requested until then.
type limitedError struct{ until time.Time }

func (e *limitedError) Error() string {
	mins := max(1, int(math.Ceil(time.Until(e.until).Minutes())))
	return fmt.Sprintf("Google is limiting requests. Trending searches will retry in about %d min.", mins)
}

// NewsLink is an article Google attached to a trending search.
type NewsLink struct {
	Title  string `json:"title"`
	URL    string `json:"url"`
	Source string `json:"source"`
}

// Topic is one trending search.
type Topic struct {
	Title     string     `json:"title"`
	Traffic   int        `json:"traffic"` // approximate searches, a lower bound
	First     int        `json:"first"`   // traffic when we first saw it; lower than traffic = rising
	StartedAt time.Time  `json:"startedAt"`
	News      []NewsLink `json:"news"`
}

// Live is returned by GET /api/trends/live.
type Live struct {
	Location  Location  `json:"location"`
	UpdatedAt time.Time `json:"updatedAt"`
	Stale     bool      `json:"stale"` // the last refresh failed; topics are older
	Topics    []Topic   `json:"topics"`
}

// liveState accumulates one location's topics: the feed only lists the newest ten,
// so keeping what we have seen for 24h builds the fuller list.
type liveState struct {
	mu        sync.Mutex // held during a fetch, so concurrent viewers share it
	topics    map[string]*Topic
	fetchedAt time.Time // last success
	triedAt   time.Time
	err       error
}

func (s *Service) state(code string) *liveState {
	s.mu.Lock()
	defer s.mu.Unlock()
	st := s.live[code]
	if st == nil {
		st = &liveState{topics: map[string]*Topic{}}
		s.live[code] = st
	}
	return st
}

// Live returns a location's trending searches, refreshing them when due.
func (s *Service) Live(ctx context.Context, loc Location) (Live, error) {
	st := s.state(loc.Code)
	st.mu.Lock()
	defer st.mu.Unlock()
	now := time.Now().UTC()
	wait := liveTTL
	if st.err != nil {
		wait = time.Minute
	}
	tried := now.Sub(st.triedAt) >= wait
	if tried {
		st.triedAt = now
		body, err := s.googleGet(ctx, s.googleBase+"/trending/rss?geo="+url.QueryEscape(loc.Code))
		var fresh []Topic
		if err == nil {
			fresh, err = parseTrending(body)
		}
		st.err = err
		if err == nil {
			st.merge(fresh)
			st.fetchedAt = now
		}
	}
	st.prune(now)
	out := Live{Location: loc, UpdatedAt: st.fetchedAt, Stale: st.err != nil, Topics: make([]Topic, 0, len(st.topics))}
	for _, t := range st.topics {
		out.Topics = append(out.Topics, *t)
	}
	sort.Slice(out.Topics, func(i, j int) bool {
		a, b := out.Topics[i], out.Topics[j]
		if a.Traffic != b.Traffic {
			return a.Traffic > b.Traffic
		}
		if !a.StartedAt.Equal(b.StartedAt) {
			return a.StartedAt.After(b.StartedAt)
		}
		return a.Title < b.Title
	})
	if tried {
		s.save(loc.Code, out)
	}
	if st.err != nil && len(out.Topics) == 0 {
		return Live{}, st.err
	}
	return out, nil
}

// save records a location's topics and the cool-off in the state file.
func (s *Service) save(code string, l Live) {
	if s.path == "" {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if !l.UpdatedAt.IsZero() {
		s.saved.Live[code] = savedLive{l.UpdatedAt, l.Topics}
	}
	data, err := json.Marshal(s.saved)
	if err == nil {
		err = sources.WriteFile(s.path, data)
	}
	if err != nil {
		log.Printf("trends: save %s: %v", s.path, err)
	}
}

// googleGet fetches from Google unless a cool-off is running. The cool-off covers
// every location and doubles each time Google is still refusing afterwards.
func (s *Service) googleGet(ctx context.Context, u string) ([]byte, error) {
	s.mu.Lock()
	until := s.saved.CoolUntil
	s.mu.Unlock()
	if time.Now().Before(until) {
		return nil, &limitedError{until}
	}
	body, err := sources.HTTPGet(ctx, s.client, u, nil)
	s.mu.Lock()
	defer s.mu.Unlock()
	if statusCode(err) != http.StatusTooManyRequests {
		if err == nil {
			s.saved.CoolOff = 0
		}
		return body, err
	}
	if time.Now().After(s.saved.CoolUntil) { // not already extended by a parallel request
		s.saved.CoolOff = min(maxCoolOff, max(minCoolOff, 2*s.saved.CoolOff))
		s.saved.CoolUntil = time.Now().Add(s.saved.CoolOff)
	}
	return nil, &limitedError{s.saved.CoolUntil}
}

func (st *liveState) merge(fresh []Topic) {
	for _, f := range fresh {
		key := strings.ToLower(f.Title)
		old := st.topics[key]
		if old != nil {
			f.First = old.First
			if len(f.News) == 0 {
				f.News = old.News
			}
		}
		st.topics[key] = &f
	}
}

func (st *liveState) prune(now time.Time) {
	for key, t := range st.topics {
		if now.Sub(t.StartedAt) > liveWindow {
			delete(st.topics, key)
		}
	}
}

func parseTrending(body []byte) ([]Topic, error) {
	var doc struct {
		XMLName xml.Name `xml:"rss"`
		Items   []struct {
			Title   string `xml:"title"`
			Traffic string `xml:"approx_traffic"`
			PubDate string `xml:"pubDate"`
			News    []struct {
				Title  string `xml:"news_item_title"`
				URL    string `xml:"news_item_url"`
				Source string `xml:"news_item_source"`
			} `xml:"news_item"`
		} `xml:"channel>item"`
	}
	if err := xml.Unmarshal(body, &doc); err != nil {
		return nil, fmt.Errorf("parse trending feed: %w", err)
	}
	out := make([]Topic, 0, len(doc.Items))
	for _, it := range doc.Items {
		started, err := time.Parse(time.RFC1123Z, strings.TrimSpace(it.PubDate))
		title := strings.TrimSpace(it.Title)
		if title == "" || err != nil {
			continue
		}
		n := parseTraffic(it.Traffic)
		t := Topic{Title: title, Traffic: n, First: n, StartedAt: started.UTC(), News: []NewsLink{}}
		for _, n := range it.News {
			if strings.HasPrefix(n.URL, "https://") || strings.HasPrefix(n.URL, "http://") { // never pass on javascript: links
				t.News = append(t.News, NewsLink{Title: strings.TrimSpace(n.Title), URL: n.URL, Source: strings.TrimSpace(n.Source)})
			}
		}
		out = append(out, t)
	}
	return out, nil
}

// parseTraffic reads "5000+", "5,000+", "20K+" and "1M+".
func parseTraffic(s string) int {
	s = strings.ToUpper(strings.TrimSuffix(strings.ReplaceAll(strings.TrimSpace(s), ",", ""), "+"))
	mult := 1
	switch {
	case strings.HasSuffix(s, "K"):
		s, mult = s[:len(s)-1], 1_000
	case strings.HasSuffix(s, "M"):
		s, mult = s[:len(s)-1], 1_000_000
	}
	n, err := strconv.Atoi(s)
	if err != nil || n < 0 {
		return 0
	}
	return n * mult
}
