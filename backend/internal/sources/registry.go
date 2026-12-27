// Package sources implements Versus's plug-and-play news/data sources.
//
// A source *type* is a Plugin (one file that self-registers in init); a source
// *instance* is a model.DataSource kept in the JSON config file and managed at
// runtime through /api/sources. See docs/DATA_SOURCES.md.
package sources

import (
	"context"
	"sort"
	"strings"
	"sync"

	"versus/internal/model"
)

// Plugin is a source type ("rss", "json", "webhook", ...).
// Implementations must be safe for concurrent use.
type Plugin interface {
	// Kind returns metadata and the config-form schema. Field key "url" maps
	// to DataSource.URL; any other key maps to DataSource.Options[key].
	Kind() model.SourceKind
	// Validate checks a source's config before it is saved or fetched.
	Validate(src model.DataSource) error
	// Fetch returns the source's current items. The manager normalises them
	// (IDs, category, tickers, sentiment, market links). Push-only kinds return nil, nil.
	Fetch(ctx context.Context, src model.DataSource) ([]model.NewsItem, error)
}

var (
	registryMu sync.RWMutex
	registry   = map[string]Plugin{}
)

// builtinOrder controls the order of Kinds() (the UI's kind picker).
var builtinOrder = map[string]int{"rss": 1, "gdelt": 2, "json": 3, "webhook": 4, "sample": 5}

// Register makes a plugin available. Call it from an init function.
// It panics on an empty or duplicate kind (like database/sql.Register).
func Register(p Plugin) {
	kind := normalizeKind(p.Kind().Kind)
	if kind == "" {
		panic("sources: Register called with an empty kind")
	}
	registryMu.Lock()
	defer registryMu.Unlock()
	if _, dup := registry[kind]; dup {
		panic("sources: duplicate plugin kind " + kind)
	}
	registry[kind] = p
}

// Get returns the plugin registered for kind.
func Get(kind string) (Plugin, bool) {
	registryMu.RLock()
	defer registryMu.RUnlock()
	p, ok := registry[normalizeKind(kind)]
	return p, ok
}

// Kinds lists every registered kind: built-ins first, then alphabetical.
func Kinds() []model.SourceKind {
	registryMu.RLock()
	out := make([]model.SourceKind, 0, len(registry))
	for _, p := range registry {
		k := p.Kind()
		if k.Fields == nil {
			k.Fields = []model.SourceField{}
		}
		out = append(out, k)
	}
	registryMu.RUnlock()
	sort.Slice(out, func(i, j int) bool {
		ri, rj := kindRank(out[i].Kind), kindRank(out[j].Kind)
		if ri != rj {
			return ri < rj
		}
		return out[i].Kind < out[j].Kind
	})
	return out
}

func kindNames() []string {
	ks := Kinds()
	names := make([]string, len(ks))
	for i, k := range ks {
		names[i] = k.Kind
	}
	return names
}

// isPullKind reports whether kind is registered and polled (vs. push-only).
func isPullKind(kind string) (pull, known bool) {
	p, ok := Get(kind)
	if !ok {
		return false, false
	}
	return p.Kind().Pull, true
}

func kindRank(k string) int {
	if r, ok := builtinOrder[k]; ok {
		return r
	}
	return 100
}

func normalizeKind(k string) string { return strings.ToLower(strings.TrimSpace(k)) }
