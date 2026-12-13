package sources

import (
	"bytes"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"strings"
	"time"

	"versus/internal/model"
)

const (
	maxConfigBody  = 1 << 20  // 1 MB
	maxIngestBody  = 10 << 20 // 10 MB
	maxIngestItems = 1000
	secretHeader   = "X-Versus-Secret"
)

// RegisterRoutes registers every /api/sources route on mux.
func (m *Manager) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/sources", m.handleList)
	mux.HandleFunc("POST /api/sources", m.handleCreate)
	mux.HandleFunc("GET /api/sources/kinds", m.handleKinds)
	mux.HandleFunc("GET /api/sources/presets", m.handlePresets)
	mux.HandleFunc("GET /api/sources/{id}", m.handleGet)
	mux.HandleFunc("PATCH /api/sources/{id}", m.handlePatch)
	mux.HandleFunc("DELETE /api/sources/{id}", m.handleDelete)
	mux.HandleFunc("POST /api/sources/{id}/refresh", m.handleRefresh)
	mux.HandleFunc("POST /api/sources/{id}/ingest", m.handleIngest)
}

func (m *Manager) handleList(w http.ResponseWriter, _ *http.Request) {
	m.mu.Lock()
	list := m.sortedLocked()
	out := make([]model.DataSource, 0, len(list))
	for _, st := range list {
		out = append(out, m.snapshotLocked(st))
	}
	m.mu.Unlock()
	writeJSON(w, http.StatusOK, out)
}

func (m *Manager) handleKinds(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, Kinds())
}

func (m *Manager) handlePresets(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, Presets())
}

func (m *Manager) handleGet(w http.ResponseWriter, r *http.Request) {
	m.mu.Lock()
	defer m.mu.Unlock()
	st, ok := m.srcs[r.PathValue("id")]
	if !ok {
		writeError(w, http.StatusNotFound, "source not found")
		return
	}
	writeJSON(w, http.StatusOK, m.snapshotLocked(st))
}

func (m *Manager) handleCreate(w http.ResponseWriter, r *http.Request) {
	var in model.DataSourceInput
	if err := decodeBody(w, r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	name, kind := strings.TrimSpace(deref(in.Name)), normalizeKind(deref(in.Kind))
	switch {
	case name == "":
		writeError(w, http.StatusBadRequest, "name is required")
		return
	case kind == "":
		writeError(w, http.StatusBadRequest, "kind is required (available: "+strings.Join(kindNames(), ", ")+")")
		return
	}
	p, ok := Get(kind)
	if !ok {
		writeError(w, http.StatusBadRequest, unknownKindError(kind))
		return
	}
	category, err := parseCategory(deref(in.Category))
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	src := model.DataSource{
		Name:        name,
		Kind:        kind,
		URL:         strings.TrimSpace(deref(in.URL)),
		Category:    category,
		Enabled:     in.Enabled == nil || *in.Enabled,
		IntervalSec: defaultInterval,
		Options:     mergeOptions(nil, in.Options),
		CreatedAt:   time.Now().UTC(),
	}
	if in.IntervalSec != nil {
		src.IntervalSec = normalizeInterval(*in.IntervalSec)
	}
	if err := p.Validate(src); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	src.Status = initialStatus(src)

	m.mu.Lock()
	src.ID = m.newIDLocked(name)
	st := &sourceState{src: src}
	m.srcs[src.ID] = st
	m.persistLocked()
	out := m.snapshotLocked(st)
	m.mu.Unlock()

	if src.Enabled && p.Kind().Pull {
		m.fetchAsync(src.ID)
	}
	writeJSON(w, http.StatusCreated, out)
}

func (m *Manager) handlePatch(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var in model.DataSourceInput
	if err := decodeBody(w, r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	m.mu.Lock()
	st, ok := m.srcs[id]
	if !ok {
		m.mu.Unlock()
		writeError(w, http.StatusNotFound, "source not found")
		return
	}
	cur := st.src
	next, err := applyPatch(cur, in)
	if err != nil {
		m.mu.Unlock()
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	p, known := Get(cur.Kind)
	if known {
		if err := p.Validate(next); err != nil {
			m.mu.Unlock()
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
	}
	relevant := next.URL != cur.URL || next.Name != cur.Name || next.Category != cur.Category ||
		next.Enabled != cur.Enabled || !maps.Equal(next.Options, cur.Options)
	if relevant {
		st.version++ // in-flight fetches with the old config are discarded
	}
	switch {
	case !next.Enabled:
		next.Status, next.LastError, next.ItemCount = statusDisabled, "", 0
		if cur.Enabled {
			m.sink.RemoveSourceNews(id)
		}
	case !known:
		next.Status, next.LastError = statusError, unknownKindError(cur.Kind)
	case !cur.Enabled: // re-enabled
		next.Status, next.LastError = statusIdle, ""
	}
	st.src = next
	m.persistLocked()
	out := m.snapshotLocked(st)
	m.mu.Unlock()

	if next.Enabled && known && p.Kind().Pull && relevant {
		m.fetchAsync(id)
	}
	writeJSON(w, http.StatusOK, out)
}

// applyPatch applies a partial update; Kind is immutable.
func applyPatch(cur model.DataSource, in model.DataSourceInput) (model.DataSource, error) {
	next := cur
	if in.Kind != nil && normalizeKind(*in.Kind) != cur.Kind {
		return cur, errors.New("kind cannot be changed; create a new source instead")
	}
	if in.Name != nil {
		if next.Name = strings.TrimSpace(*in.Name); next.Name == "" {
			return cur, errors.New("name cannot be empty")
		}
	}
	if in.URL != nil {
		next.URL = strings.TrimSpace(*in.URL)
	}
	if in.Category != nil {
		c, err := parseCategory(*in.Category)
		if err != nil {
			return cur, err
		}
		next.Category = c
	}
	if in.Enabled != nil {
		next.Enabled = *in.Enabled
	}
	if in.IntervalSec != nil {
		next.IntervalSec = normalizeInterval(*in.IntervalSec)
	}
	next.Options = mergeOptions(cur.Options, in.Options)
	return next, nil
}

func (m *Manager) handleDelete(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.srcs[id]; !ok {
		writeError(w, http.StatusNotFound, "source not found")
		return
	}
	delete(m.srcs, id)
	m.sink.RemoveSourceNews(id)
	m.persistLocked()
	w.WriteHeader(http.StatusNoContent)
}

// handleRefresh fetches a pull source synchronously and returns its new status.
func (m *Manager) handleRefresh(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	m.mu.Lock()
	st, ok := m.srcs[id]
	var kind string
	var enabled bool
	if ok {
		kind, enabled = st.src.Kind, st.src.Enabled
	}
	m.mu.Unlock()
	if !ok {
		writeError(w, http.StatusNotFound, "source not found")
		return
	}
	pull, known := isPullKind(kind)
	switch {
	case !known:
		writeError(w, http.StatusBadRequest, unknownKindError(kind))
		return
	case !pull:
		writeError(w, http.StatusBadRequest, fmt.Sprintf("%s sources are push-only: POST items to /api/sources/%s/ingest", kind, id))
		return
	case !enabled:
		writeError(w, http.StatusConflict, "source is disabled")
		return
	}
	// Detached from the request so a client disconnect doesn't record "context canceled".
	m.fetch(m.baseContext(), id)
	m.handleGet(w, r)
}

// handleIngest accepts pushed items: {"items":[...]}, a bare array, or one item.
func (m *Manager) handleIngest(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	m.mu.Lock()
	st, ok := m.srcs[id]
	var src model.DataSource
	if ok {
		src = cloneSource(st.src)
	}
	m.mu.Unlock()
	if !ok {
		writeError(w, http.StatusNotFound, "source not found")
		return
	}
	pull, known := isPullKind(src.Kind)
	switch {
	case !known:
		writeError(w, http.StatusBadRequest, unknownKindError(src.Kind))
		return
	case pull:
		writeError(w, http.StatusBadRequest, fmt.Sprintf("%q is a %s (pull) source; only push kinds such as webhook accept ingest", src.Name, src.Kind))
		return
	case !src.Enabled:
		writeError(w, http.StatusConflict, "source is disabled")
		return
	}
	if secret := src.Options["secret"]; secret != "" &&
		subtle.ConstantTimeCompare([]byte(r.Header.Get(secretHeader)), []byte(secret)) != 1 {
		writeError(w, http.StatusUnauthorized, "missing or invalid "+secretHeader+" header")
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxIngestBody))
	if err != nil {
		writeError(w, http.StatusRequestEntityTooLarge, fmt.Sprintf("body too large (max %d MB)", maxIngestBody>>20))
		return
	}
	in, err := parseIngestBody(body)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	raw := make([]model.NewsItem, 0, len(in))
	given := make([]bool, 0, len(in))
	for _, x := range in {
		it := model.NewsItem{Title: x.Title, URL: x.URL, Summary: x.Summary, Source: x.Source,
			Category: x.Category, ImageURL: x.ImageURL, Tickers: x.Tickers}
		if t, ok := parseTime(x.PublishedAt); ok {
			it.PublishedAt = t
		}
		if x.Sentiment != nil {
			it.Sentiment = *x.Sentiment
		}
		raw = append(raw, it)
		given = append(given, x.Sentiment != nil)
	}
	items := enrichBatch(src, raw, given, m.sink.MarketsSnapshot(), time.Now().UTC())

	m.mu.Lock()
	defer m.mu.Unlock()
	st, ok = m.srcs[id]
	switch {
	case !ok:
		writeError(w, http.StatusNotFound, "source not found")
		return
	case !st.src.Enabled:
		writeError(w, http.StatusConflict, "source is disabled")
		return
	}
	m.applyLocked(st, items, nil)
	writeJSON(w, http.StatusOK, model.IngestResponse{Accepted: len(items), Source: m.snapshotLocked(st)})
}

func parseIngestBody(body []byte) ([]model.IngestItem, error) {
	b := bytes.TrimSpace(body)
	if len(b) == 0 {
		return nil, errors.New(`empty body: send {"items":[...]}, an array of items, or a single item`)
	}
	var items []model.IngestItem
	switch b[0] {
	case '[':
		if err := json.Unmarshal(b, &items); err != nil {
			return nil, fmt.Errorf("invalid JSON: %v", err)
		}
	case '{':
		var probe map[string]json.RawMessage
		if err := json.Unmarshal(b, &probe); err != nil {
			return nil, fmt.Errorf("invalid JSON: %v", err)
		}
		if _, wrapped := probe["items"]; wrapped {
			var req model.IngestRequest
			if err := json.Unmarshal(b, &req); err != nil {
				return nil, fmt.Errorf("invalid JSON: %v", err)
			}
			items = req.Items
		} else {
			var one model.IngestItem
			if err := json.Unmarshal(b, &one); err != nil {
				return nil, fmt.Errorf("invalid JSON: %v", err)
			}
			items = []model.IngestItem{one}
		}
	default:
		return nil, errors.New(`body must be {"items":[...]}, an array of items, or a single item object`)
	}
	if len(items) > maxIngestItems {
		return nil, fmt.Errorf("too many items (max %d per request)", maxIngestItems)
	}
	return items, nil
}

func parseCategory(s string) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" || strings.EqualFold(s, "auto") {
		return "", nil
	}
	if c := canonicalCategory(s); c != "" {
		return c, nil
	}
	return "", fmt.Errorf("unknown category %q (use one of %s, or empty to auto-detect)", s, strings.Join(Categories, ", "))
}

func decodeBody(w http.ResponseWriter, r *http.Request, dst any) error {
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxConfigBody)).Decode(dst); err != nil {
		if errors.Is(err, io.EOF) {
			return errors.New("request body is empty")
		}
		return fmt.Errorf("invalid JSON body: %v", err)
	}
	return nil
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}
