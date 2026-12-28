// Package trends serves real search and reading trends by location: Google's
// trending-searches feed (live) and Wikimedia page views (daily history).
package trends

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"log"
	"net/http"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	maxFollowed = 10 // locations refreshed in the background
	followGap   = 5 * time.Second
	followEvery = liveTTL + time.Minute // must exceed liveTTL, or every other round finds the cache still fresh
)

const maxQuery = 400 // bytes; Indic scripts use 3 per character

var reLang = regexp.MustCompile(`^[a-z][a-z-]{1,15}$`) // it becomes part of a hostname

// Service fetches and caches trend data. Create it with New.
type Service struct {
	client                            *http.Client
	googleBase, wikiBase, metricsBase string // overridden in tests
	path                              string // state file; "" = keep nothing

	mu    sync.Mutex
	live  map[string]*liveState
	wiki  map[string]cached
	saved savedState

	wikiMu sync.Mutex
}

// savedState is what a restart must not lose: the topics collected so far, and
// Google's request to slow down.
type savedState struct {
	CoolUntil time.Time            `json:"coolUntil"` // no Google requests before this
	CoolOff   time.Duration        `json:"coolOff"`
	Viewed    map[string]time.Time `json:"viewed"` // location code -> last request; these keep refreshing
	Live      map[string]savedLive `json:"live"`
}

type savedLive struct {
	FetchedAt time.Time `json:"fetchedAt"`
	Topics    []Topic   `json:"topics"`
}

// New returns a Service that already follows India and the US. It restores its
// state from path and saves it there ("" = neither).
func New(path string) *Service {
	now := time.Now()
	s := &Service{
		client:      &http.Client{Timeout: 15 * time.Second},
		googleBase:  "https://trends.google.com",
		wikiBase:    "https://{lang}.wikipedia.org",
		metricsBase: "https://wikimedia.org/api/rest_v1/metrics",
		path:        path,
		live:        map[string]*liveState{},
		wiki:        map[string]cached{},
	}
	if path != "" {
		if data, err := os.ReadFile(path); err == nil {
			err = json.Unmarshal(data, &s.saved)
			if err != nil {
				log.Printf("trends: ignoring %s: %v", path, err)
				s.saved = savedState{}
			}
		} else if !errors.Is(err, fs.ErrNotExist) {
			log.Printf("trends: %v", err)
		}
	}
	if s.saved.Viewed == nil {
		s.saved.Viewed = map[string]time.Time{"IN": now, "US": now}
	}
	if s.saved.Live == nil {
		s.saved.Live = map[string]savedLive{}
	}
	for code, l := range s.saved.Live {
		st := &liveState{topics: map[string]*Topic{}, fetchedAt: l.FetchedAt, triedAt: l.FetchedAt}
		for _, t := range l.Topics {
			st.topics[strings.ToLower(t.Title)] = &t
		}
		s.live[code] = st
	}
	return s
}

// Start keeps the most recently viewed locations fresh for 24h, so the list builds
// up while nobody is looking. It returns when ctx ends.
func (s *Service) Start(ctx context.Context) {
	t := time.NewTicker(followEvery)
	defer t.Stop()
	for {
		s.refreshFollowed(ctx)
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

func (s *Service) refreshFollowed(ctx context.Context) {
	s.mu.Lock()
	viewed := s.saved.Viewed
	var due []string
	for code, at := range viewed {
		if time.Since(at) > liveWindow {
			delete(viewed, code)
			delete(s.live, code)
			delete(s.saved.Live, code)
			continue
		}
		due = append(due, code)
	}
	sort.Slice(due, func(i, j int) bool { return viewed[due[i]].After(viewed[due[j]]) })
	s.mu.Unlock()
	for i, code := range due[:min(len(due), maxFollowed)] {
		if i > 0 {
			select {
			case <-ctx.Done():
				return
			case <-time.After(followGap):
			}
		}
		if loc, ok := findLocation(code); ok {
			if _, err := s.Live(ctx, loc); err != nil {
				log.Printf("trends %s: %v", code, err)
			}
		}
	}
}

// RegisterRoutes adds the /api/trends/* endpoints.
func (s *Service) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/trends/live", s.handleLive)
	s.RegisterReading(mux)
}

// RegisterReading adds only the endpoints that need no Google data. Google does
// not let other websites read its feed, so the public site has just these.
func (s *Service) RegisterReading(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/trends/locations", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, locations)
	})
	mux.HandleFunc("GET /api/trends/top", s.handleTop)
	mux.HandleFunc("GET /api/trends/interest", s.handleInterest)
}

func location(w http.ResponseWriter, r *http.Request) (Location, bool) {
	code := r.URL.Query().Get("geo")
	if code == "" {
		code = "IN"
	}
	loc, ok := findLocation(code)
	if !ok {
		writeError(w, http.StatusBadRequest, "unknown location; see /api/trends/locations")
	}
	return loc, ok
}

func (s *Service) handleLive(w http.ResponseWriter, r *http.Request) {
	loc, ok := location(w, r)
	if !ok {
		return
	}
	s.mu.Lock()
	s.saved.Viewed[loc.Code] = time.Now()
	s.mu.Unlock()
	// A viewer closing the page must not fail the fetch for others waiting on it.
	out, err := s.Live(context.WithoutCancel(r.Context()), loc)
	respond(w, out, err)
}

func (s *Service) handleTop(w http.ResponseWriter, r *http.Request) {
	loc, ok := location(w, r)
	if !ok {
		return
	}
	out, err := s.Top(r.Context(), loc.country(), time.Now())
	respond(w, out, err)
}

func (s *Service) handleInterest(w http.ResponseWriter, r *http.Request) {
	p := r.URL.Query()
	q, title := strings.TrimSpace(p.Get("q")), strings.TrimSpace(p.Get("title"))
	lang := p.Get("lang")
	if q == "" || len(q) > maxQuery || len(title) > 2*maxQuery {
		writeError(w, http.StatusBadRequest, "q is required (at most 400 bytes)")
		return
	}
	if lang != "" && !reLang.MatchString(lang) {
		writeError(w, http.StatusBadRequest, "lang must be a Wikipedia language code such as en or hi")
		return
	}
	days := 30
	if v := p.Get("days"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 7 || n > 365 {
			writeError(w, http.StatusBadRequest, "days must be between 7 and 365")
			return
		}
		days = n
	}
	out, err := s.Interest(r.Context(), q, title, lang, days, time.Now())
	respond(w, out, err)
}

func respond(w http.ResponseWriter, v any, err error) {
	var limited *limitedError
	if errors.As(err, &limited) {
		writeError(w, http.StatusServiceUnavailable, limited.Error())
		return
	}
	if err != nil {
		log.Printf("trends: %v", err)
		writeError(w, http.StatusBadGateway, "trend data is unavailable right now, try again in a minute")
		return
	}
	writeJSON(w, http.StatusOK, v)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}
