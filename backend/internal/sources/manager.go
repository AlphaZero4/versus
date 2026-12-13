package sources

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"versus/internal/model"
)

const (
	statusIdle     = "idle"
	statusOK       = "ok"
	statusError    = "error"
	statusDisabled = "disabled"

	defaultInterval = 600 // seconds
	minInterval     = 30  // seconds
	pollTick        = 5 * time.Second
	fetchTimeout    = 20 * time.Second
)

// Manager owns the configured data sources: it persists their config, polls
// pull sources on their interval, accepts pushed items and serves /api/sources.
type Manager struct {
	sink model.NewsSink
	path string // JSON config file ("" = in-memory only)

	mu   sync.Mutex
	srcs map[string]*sourceState
	base context.Context // set by Start; parent of background fetches
	bg   sync.WaitGroup  // background fetches (tests wait on it)
}

type sourceState struct {
	src         model.DataSource // config + runtime status
	version     uint64           // bumped when fetch-relevant config changes
	fetching    bool
	again       bool          // another fetch was requested while fetching
	done        chan struct{} // closed when the current fetch run ends
	lastAttempt time.Time
}

// sourceConfig is what the config file stores: config fields only, never runtime status.
type sourceConfig struct {
	ID          string            `json:"id"`
	Name        string            `json:"name"`
	Kind        string            `json:"kind"`
	URL         string            `json:"url,omitempty"`
	Category    string            `json:"category,omitempty"`
	Enabled     bool              `json:"enabled"`
	IntervalSec int               `json:"intervalSec"`
	Options     map[string]string `json:"options,omitempty"`
	CreatedAt   time.Time         `json:"createdAt"`
}

// NewManager loads configPath (a JSON array of sources). If the file is missing
// or empty it is created with the default sources.
func NewManager(sink model.NewsSink, configPath string) (*Manager, error) {
	if sink == nil {
		return nil, errors.New("sources: nil sink")
	}
	m := &Manager{sink: sink, path: configPath, srcs: map[string]*sourceState{}}
	if err := m.load(); err != nil {
		return nil, err
	}
	return m, nil
}

// Start fetches every enabled pull source now, then re-fetches each one when its
// interval has elapsed. It blocks until ctx is done.
func (m *Manager) Start(ctx context.Context) {
	m.mu.Lock()
	m.base = ctx
	m.mu.Unlock()
	m.pollDue()
	t := time.NewTicker(pollTick)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			m.pollDue()
		}
	}
}

func (m *Manager) pollDue() {
	now := time.Now()
	var due []string
	m.mu.Lock()
	for id, st := range m.srcs {
		if !st.src.Enabled || st.fetching {
			continue
		}
		if pull, known := isPullKind(st.src.Kind); !pull || !known {
			continue
		}
		every := time.Duration(normalizeInterval(st.src.IntervalSec)) * time.Second
		if st.lastAttempt.IsZero() || now.Sub(st.lastAttempt) >= every {
			due = append(due, id)
		}
	}
	m.mu.Unlock()
	for _, id := range due {
		m.fetchAsync(id)
	}
}

func (m *Manager) baseContext() context.Context {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.base == nil {
		return context.Background()
	}
	return m.base
}

func (m *Manager) fetchAsync(id string) {
	ctx := m.baseContext()
	m.bg.Add(1)
	go func() {
		defer m.bg.Done()
		m.fetch(ctx, id)
	}()
}

// fetch runs one fetch of a pull source and records the outcome. If a fetch is
// already running it asks that run to go again and waits for it, so callers
// always observe a result based on the latest config.
func (m *Manager) fetch(ctx context.Context, id string) {
	m.mu.Lock()
	st, ok := m.srcs[id]
	if !ok || !st.src.Enabled {
		m.mu.Unlock()
		return
	}
	p, known := Get(st.src.Kind)
	if !known {
		st.src.Status, st.src.LastError = statusError, unknownKindError(st.src.Kind)
		m.mu.Unlock()
		return
	}
	if !p.Kind().Pull {
		m.mu.Unlock()
		return
	}
	if st.fetching {
		st.again = true
		done := st.done
		m.mu.Unlock()
		select {
		case <-done:
		case <-ctx.Done():
		}
		return
	}
	st.fetching = true
	st.done = make(chan struct{})
	done := st.done
	m.mu.Unlock()
	defer close(done)

	for {
		m.mu.Lock()
		st, ok = m.srcs[id]
		if !ok { // deleted
			m.mu.Unlock()
			return
		}
		if !st.src.Enabled || ctx.Err() != nil {
			st.fetching, st.again = false, false
			m.mu.Unlock()
			return
		}
		st.again = false
		st.lastAttempt = time.Now()
		src, ver := cloneSource(st.src), st.version
		m.mu.Unlock()

		items, err := m.runPlugin(ctx, p, src)

		m.mu.Lock()
		st, ok = m.srcs[id]
		if !ok { // deleted mid-fetch: drop the result
			m.mu.Unlock()
			return
		}
		if st.version == ver && st.src.Enabled { // config unchanged since the fetch began
			m.applyLocked(st, items, err)
		}
		if st.again && st.src.Enabled && ctx.Err() == nil {
			m.mu.Unlock()
			continue
		}
		st.fetching, st.again = false, false
		m.mu.Unlock()
		return
	}
}

// runPlugin validates, fetches (with a timeout) and enriches; plugin panics become errors.
func (m *Manager) runPlugin(ctx context.Context, p Plugin, src model.DataSource) (items []model.NewsItem, err error) {
	defer func() {
		if r := recover(); r != nil {
			items, err = nil, fmt.Errorf("plugin %q panicked: %v", src.Kind, r)
		}
	}()
	if err := p.Validate(src); err != nil {
		return nil, err
	}
	fctx, cancel := context.WithTimeout(ctx, fetchTimeout)
	defer cancel()
	raw, err := p.Fetch(fctx, src)
	if err != nil {
		return nil, err
	}
	return enrichBatch(src, raw, nil, m.sink.MarketsSnapshot(), time.Now().UTC()), nil
}

// applyLocked records a fetch/ingest outcome. On error the old items are kept.
func (m *Manager) applyLocked(st *sourceState, items []model.NewsItem, err error) {
	if err != nil {
		st.src.Status = statusError
		st.src.LastError = truncate(err.Error(), 500)
		return
	}
	if len(items) > 0 {
		m.sink.UpsertNews(st.src.ID, items)
	}
	now := time.Now().UTC()
	st.src.Status = statusOK
	st.src.LastFetchedAt = &now
	st.src.LastError = ""
	st.src.ItemCount = m.sink.SourceNewsCount(st.src.ID)
}

// snapshotLocked returns an API copy of the source (secrets masked, live item count).
func (m *Manager) snapshotLocked(st *sourceState) model.DataSource {
	s := st.src
	s.Options = maskOptions(st.src.Options)
	if st.src.LastFetchedAt != nil {
		t := *st.src.LastFetchedAt
		s.LastFetchedAt = &t
	}
	if s.Enabled {
		s.ItemCount = m.sink.SourceNewsCount(s.ID)
	} else {
		s.Status, s.ItemCount = statusDisabled, 0
	}
	return s
}

// sortedLocked returns the sources oldest first.
func (m *Manager) sortedLocked() []*sourceState {
	list := make([]*sourceState, 0, len(m.srcs))
	for _, st := range m.srcs {
		list = append(list, st)
	}
	sort.Slice(list, func(i, j int) bool {
		a, b := list[i].src, list[j].src
		if !a.CreatedAt.Equal(b.CreatedAt) {
			return a.CreatedAt.Before(b.CreatedAt)
		}
		return a.ID < b.ID
	})
	return list
}

// ---------- config file ----------

func defaultSources() []sourceConfig {
	return []sourceConfig{
		{Name: "Sample feed", Kind: "sample", Enabled: true, IntervalSec: 300},
		{Name: "The Verge", Kind: "rss", URL: "https://www.theverge.com/rss/index.xml", Category: "Tech", Enabled: true, IntervalSec: defaultInterval},
		{Name: "Washington Post — Politics", Kind: "rss", URL: "https://feeds.washingtonpost.com/rss/politics", Category: "Politics", Enabled: true, IntervalSec: defaultInterval},
		{Name: "Washington Post — Business", Kind: "rss", URL: "https://feeds.washingtonpost.com/rss/business", Category: "Economy", Enabled: true, IntervalSec: defaultInterval},
	}
}

func (m *Manager) load() error {
	var cfgs []sourceConfig
	bootstrap := true
	if m.path != "" {
		data, err := os.ReadFile(m.path)
		switch {
		case err == nil && len(bytes.TrimSpace(data)) > 0:
			if err := json.Unmarshal(data, &cfgs); err != nil {
				return fmt.Errorf("sources: parse %s: %w", m.path, err)
			}
			bootstrap = false
		case err != nil && !errors.Is(err, fs.ErrNotExist):
			return fmt.Errorf("sources: read %s: %w", m.path, err)
		}
	}
	if bootstrap {
		cfgs = defaultSources()
	}
	dirty := bootstrap
	base := time.Now().UTC()
	for i, c := range cfgs {
		src, changed := m.fromConfig(c, base.Add(time.Duration(i)*time.Millisecond))
		dirty = dirty || changed
		m.srcs[src.ID] = &sourceState{src: src}
	}
	if dirty {
		m.persistLocked()
	}
	return nil
}

// fromConfig normalises one config entry; changed=true if it must be re-saved.
func (m *Manager) fromConfig(c sourceConfig, created time.Time) (model.DataSource, bool) {
	src := model.DataSource{
		ID:          strings.TrimSpace(c.ID),
		Name:        strings.TrimSpace(c.Name),
		Kind:        normalizeKind(c.Kind),
		URL:         strings.TrimSpace(c.URL),
		Category:    canonicalCategory(c.Category),
		Enabled:     c.Enabled,
		IntervalSec: normalizeInterval(c.IntervalSec),
		Options:     mergeOptions(nil, c.Options),
		CreatedAt:   c.CreatedAt.UTC(),
	}
	changed := src.IntervalSec != c.IntervalSec
	if src.Name == "" {
		src.Name, changed = firstNonEmpty(src.ID, src.Kind, "Source"), true
	}
	if _, dup := m.srcs[src.ID]; src.ID == "" || dup {
		src.ID, changed = m.newIDLocked(src.Name), true
	}
	if src.CreatedAt.IsZero() {
		src.CreatedAt, changed = created, true
	}
	src.Status = initialStatus(src)
	if _, known := Get(src.Kind); !known && src.Enabled {
		src.Status, src.LastError = statusError, unknownKindError(src.Kind)
	}
	return src, changed
}

func initialStatus(src model.DataSource) string {
	if !src.Enabled {
		return statusDisabled
	}
	return statusIdle
}

func (m *Manager) persistLocked() {
	if m.path == "" {
		return
	}
	if err := m.saveLocked(); err != nil {
		log.Printf("sources: save %s: %v", m.path, err)
	}
}

// saveLocked writes the config atomically (temp file + rename).
func (m *Manager) saveLocked() error {
	list := m.sortedLocked()
	cfg := make([]sourceConfig, 0, len(list))
	for _, st := range list {
		s := st.src
		cfg = append(cfg, sourceConfig{ID: s.ID, Name: s.Name, Kind: s.Kind, URL: s.URL, Category: s.Category,
			Enabled: s.Enabled, IntervalSec: s.IntervalSec, Options: s.Options, CreatedAt: s.CreatedAt})
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(cfg); err != nil {
		return err
	}
	dir := filepath.Dir(m.path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".sources-*.json.tmp")
	if err != nil {
		return err
	}
	if _, err := tmp.Write(buf.Bytes()); err != nil {
		tmp.Close()
		os.Remove(tmp.Name())
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	if err := os.Rename(tmp.Name(), m.path); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	return nil
}

// ---------- helpers ----------

// newIDLocked returns slug(name)-xxxx (4 random hex chars), unique among sources.
func (m *Manager) newIDLocked(name string) string {
	s := slug(name)
	for {
		b := make([]byte, 2)
		if _, err := rand.Read(b); err != nil {
			n := time.Now().UnixNano()
			b = []byte{byte(n), byte(n >> 8)}
		}
		id := s + "-" + hex.EncodeToString(b)
		if _, taken := m.srcs[id]; !taken {
			return id
		}
	}
}

func slug(name string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(name) {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			b.WriteRune(r)
			dash = false
		} else if !dash && b.Len() > 0 {
			b.WriteByte('-')
			dash = true
		}
	}
	s := strings.Trim(b.String(), "-")
	if len(s) > 40 {
		s = strings.Trim(s[:40], "-")
	}
	if s == "" {
		return "source"
	}
	return s
}

func normalizeInterval(sec int) int {
	switch {
	case sec <= 0:
		return defaultInterval
	case sec < minInterval:
		return minInterval
	}
	return sec
}

const maskedValue = "********"

// isSecretOption reports option keys whose values are never returned by the API.
func isSecretOption(key string) bool {
	k := strings.ToLower(key)
	for _, s := range []string{"secret", "token", "password", "auth", "apikey", "api_key"} {
		if strings.Contains(k, s) {
			return true
		}
	}
	return false
}

func maskOptions(opts map[string]string) map[string]string {
	if len(opts) == 0 {
		return nil
	}
	out := make(map[string]string, len(opts))
	for k, v := range opts {
		if isSecretOption(k) && v != "" {
			v = maskedValue
		}
		out[k] = v
	}
	return out
}

// mergeOptions returns a copy of cur with patch applied: "" deletes a key and
// the masked placeholder keeps the stored secret.
func mergeOptions(cur, patch map[string]string) map[string]string {
	out := make(map[string]string, len(cur)+len(patch))
	for k, v := range cur {
		out[k] = v
	}
	for k, v := range patch {
		k = strings.TrimSpace(k)
		switch {
		case k == "" || v == maskedValue:
		case strings.TrimSpace(v) == "":
			delete(out, k)
		default:
			out[k] = strings.TrimSpace(v)
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func cloneSource(s model.DataSource) model.DataSource {
	s.Options = mergeOptions(nil, s.Options)
	return s
}

func unknownKindError(kind string) string {
	return fmt.Sprintf("unknown source kind %q (no plugin registered; available: %s)", kind, strings.Join(kindNames(), ", "))
}
