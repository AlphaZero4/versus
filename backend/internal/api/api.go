// Package api exposes the store over HTTP/JSON. The /api/sources* routes are
// registered separately by the sources manager.
package api

import (
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"versus/internal/model"
	"versus/internal/store"
)

const maxBodyBytes = 1 << 20

// Server serves the Versus REST API.
type Server struct {
	st      *store.Store
	demo    bool // the UI warns that votes and odds are made up
	started time.Time
}

// New returns an API server backed by st.
func New(st *store.Store, demo bool) *Server { return &Server{st, demo, time.Now()} }

// Register adds every core route to mux.
func (s *Server) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/health", s.health)
	mux.HandleFunc("GET /api/categories", s.categories)
	mux.HandleFunc("GET /api/markets", s.markets)
	mux.HandleFunc("GET /api/markets/{id}", s.market)
	mux.HandleFunc("GET /api/markets/{id}/history", s.history)
	mux.HandleFunc("GET /api/markets/{id}/news", s.marketNews)
	mux.HandleFunc("POST /api/markets/{id}/vote", s.vote)
	mux.HandleFunc("GET /api/trends", s.trends)
	mux.HandleFunc("GET /api/news", s.news)
	mux.HandleFunc("GET /api/search", s.search)
	mux.HandleFunc("GET /api/signals", s.signals)
	mux.HandleFunc("GET /api/signals/export.csv", s.signalsCSV)
	mux.HandleFunc("GET /api/users/{id}", s.user)
	mux.HandleFunc("GET /api/users/{id}/votes", s.userVotes)
	mux.HandleFunc("GET /api/leaderboard", s.leaderboard)
}

func (s *Server) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"status":    "ok",
		"demo":      s.demo,
		"time":      time.Now().UTC(),
		"uptimeSec": int(time.Since(s.started).Seconds()),
		"stats":     s.st.Stats(),
	})
}

func (s *Server) categories(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.st.Categories())
}

func (s *Server) markets(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	limit, err := parseLimit(q.Get("limit"))
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, s.st.ListMarkets(q.Get("category"), q.Get("q"), q.Get("sort"), limit))
}

func (s *Server) market(w http.ResponseWriter, r *http.Request) {
	m, err := s.st.Market(r.PathValue("id"))
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, m)
}

func (s *Server) history(w http.ResponseWriter, r *http.Request) {
	pts, err := s.st.History(r.PathValue("id"), r.URL.Query().Get("range"))
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, pts)
}

func (s *Server) marketNews(w http.ResponseWriter, r *http.Request) {
	items, err := s.st.MarketNews(r.PathValue("id"))
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, items)
}

func (s *Server) vote(w http.ResponseWriter, r *http.Request) {
	var req model.VoteRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBodyBytes)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body: "+err.Error())
		return
	}
	resp, err := s.st.Vote(r.PathValue("id"), req)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) trends(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.st.Trends(r.URL.Query().Get("category")))
}

func (s *Server) news(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	limit, err := parseLimit(q.Get("limit"))
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, s.st.News(q.Get("category"), q.Get("q"), q.Get("sourceId"), limit))
}

func (s *Server) search(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.st.Search(r.URL.Query().Get("q")))
}

func (s *Server) signals(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	writeJSON(w, http.StatusOK, s.st.Signals(q.Get("category"), q.Get("ticker")))
}

var csvHeader = []string{
	"updated_at", "market_id", "question", "category", "tickers", "outcome", "probability",
	"change_1h_pp", "change_24h_pp", "vote_velocity", "conviction", "news_sentiment", "score", "direction", "votes",
}

func (s *Server) signalsCSV(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	sigs := s.st.Signals(q.Get("category"), q.Get("ticker"))
	name := "versus-signals-" + time.Now().UTC().Format("2006-01-02") + ".csv"
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", name))
	w.Header().Set("Cache-Control", "no-store")
	cw := csv.NewWriter(w)
	_ = cw.Write(csvHeader)
	for _, sg := range sigs {
		_ = cw.Write([]string{
			sg.UpdatedAt.UTC().Format(time.RFC3339),
			sg.MarketID,
			sg.Question,
			sg.Category,
			strings.Join(sg.Tickers, "|"),
			sg.OutcomeLabel,
			ff(sg.Probability, 4),
			ff(sg.Change1h, 2),
			ff(sg.Change24h, 2),
			ff(sg.VoteVelocity, 2),
			ff(sg.Conviction, 1),
			ff(sg.NewsSentiment, 3),
			ff(sg.Score, 1),
			sg.Direction,
			strconv.Itoa(sg.Votes),
		})
	}
	cw.Flush()
	if err := cw.Error(); err != nil {
		log.Printf("signals csv: %v", err)
	}
}

func (s *Server) user(w http.ResponseWriter, r *http.Request) {
	u, err := s.st.GetOrCreateUser(r.PathValue("id"))
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, u)
}

func (s *Server) userVotes(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.st.UserVotes(r.PathValue("id")))
}

func (s *Server) leaderboard(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.st.Leaderboard())
}

// ---------- helpers ----------

func parseLimit(v string) (int, error) {
	if v == "" {
		return 0, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 1 {
		return 0, errors.New("limit must be a positive integer")
	}
	return min(n, 500), nil
}

func ff(x float64, digits int) string { return strconv.FormatFloat(x, 'f', digits, 64) }

func writeJSON(w http.ResponseWriter, status int, v any) {
	b, err := json.Marshal(v)
	if err != nil {
		log.Printf("encode response: %v", err)
		writeError(w, http.StatusInternalServerError, "failed to encode response")
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_, _ = w.Write(append(b, '\n'))
}

func writeError(w http.ResponseWriter, status int, msg string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	b, _ := json.Marshal(map[string]string{"error": msg})
	_, _ = w.Write(append(b, '\n'))
}

func writeStoreError(w http.ResponseWriter, err error) {
	var se *store.Error
	if errors.As(err, &se) {
		writeError(w, se.Status, se.Msg)
		return
	}
	log.Printf("internal error: %v", err)
	writeError(w, http.StatusInternalServerError, "internal server error")
}
