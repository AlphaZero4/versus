package sources

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"versus/internal/model"
)

const jsonMaxItems = 100

// jsonPlugin polls an HTTP endpoint returning JSON — typically the owner's own
// web scraper, or APIs such as NewsAPI/GNews. Field names are auto-detected.
type jsonPlugin struct{ client *http.Client }

func newJSONPlugin() *jsonPlugin { return &jsonPlugin{client: &http.Client{Timeout: httpTimeout}} }

func init() { Register(newJSONPlugin()) }

func (p *jsonPlugin) Kind() model.SourceKind {
	opt := func(key, label, placeholder, help string) model.SourceField {
		return model.SourceField{Key: key, Label: label, Placeholder: placeholder, Help: help}
	}
	return model.SourceKind{
		Kind:        "json",
		Label:       "JSON API / your scraper",
		Description: "Polls an HTTP endpoint that returns JSON items (your own scraper, NewsAPI, GNews …). Field names are auto-detected; override them below if needed.",
		Pull:        true,
		Fields: []model.SourceField{
			{Key: "url", Label: "Endpoint URL", Placeholder: "http://localhost:9000/items", Help: "GET request; must return JSON.", Required: true},
			opt("authHeader", "Authorization header", "Bearer <token>", "Sent verbatim as the Authorization header (optional)."),
			opt("itemsPath", "Items path", "data.articles", "Dot path to the array of items. Default: the root array, or items / data / articles / results."),
			opt("titleField", "Title field", "title", "Default: title | headline."),
			opt("urlField", "URL field", "url", "Default: url | link."),
			opt("summaryField", "Summary field", "summary", "Default: summary | description | content."),
			opt("dateField", "Date field", "publishedAt", "Default: publishedAt | published_at | date | pubDate (RFC 3339, RFC 1123 or unix time)."),
			opt("imageField", "Image field", "image", "Default: image | imageUrl | image_url."),
			opt("sourceField", "Publisher field", "source", "Default: source (string or {name})."),
		},
	}
}

func (p *jsonPlugin) Validate(src model.DataSource) error { return requireHTTPURL(src.URL) }

func (p *jsonPlugin) Fetch(ctx context.Context, src model.DataSource) ([]model.NewsItem, error) {
	body, err := getFeed(ctx, p.client, src.URL, map[string]string{
		"Accept":        "application/json",
		"Authorization": src.Options["authHeader"],
	})
	if err != nil {
		return nil, err
	}
	return parseJSONItems(body, src)
}

func parseJSONItems(body []byte, src model.DataSource) ([]model.NewsItem, error) {
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.UseNumber()
	var root any
	if err := dec.Decode(&root); err != nil {
		return nil, fmt.Errorf("invalid JSON response: %w", err)
	}
	arr, err := findItems(root, src.Options["itemsPath"])
	if err != nil {
		return nil, err
	}
	opt := src.Options
	out := make([]model.NewsItem, 0, min(len(arr), jsonMaxItems))
	for _, el := range arr {
		obj, ok := el.(map[string]any)
		if !ok {
			continue
		}
		it := model.NewsItem{
			Title:       asString(pick(obj, opt["titleField"], "title", "headline", "name")),
			URL:         safeURL(asString(pick(obj, opt["urlField"], "url", "link", "href")), src.URL),
			Summary:     asString(pick(obj, opt["summaryField"], "summary", "description", "content", "body", "text")),
			ImageURL:    safeURL(asString(pick(obj, opt["imageField"], "image", "imageUrl", "image_url", "urlToImage", "thumbnail")), src.URL),
			Source:      asString(pick(obj, opt["sourceField"], "source", "publisher")),
			Category:    asString(pick(obj, opt["categoryField"], "category", "section")),
			PublishedAt: asTime(pick(obj, opt["dateField"], "publishedAt", "published_at", "date", "pubDate", "published", "createdAt", "created_at")),
			Tickers:     asStrings(pick(obj, "", "tickers", "symbols")),
		}
		if s, ok := asFloat(pick(obj, "", "sentiment")); ok {
			it.Sentiment = s
		}
		if it.Title == "" && it.URL == "" {
			continue
		}
		out = append(out, it)
		if len(out) == jsonMaxItems {
			break
		}
	}
	return out, nil
}

var itemArrayKeys = []string{"items", "data", "articles", "results", "entries", "posts", "news", "stories"}

// findItems locates the item array: itemsPath if set, else the root array or a
// well-known key (one level of nesting, e.g. {"data":{"articles":[…]}}).
func findItems(root any, path string) ([]any, error) {
	if path = strings.Trim(strings.TrimSpace(path), "."); path != "" {
		v, ok := lookupPath(root, path)
		if !ok {
			return nil, fmt.Errorf("itemsPath %q not found in response", path)
		}
		arr, ok := v.([]any)
		if !ok {
			return nil, fmt.Errorf("itemsPath %q is not an array", path)
		}
		return arr, nil
	}
	if arr, ok := root.([]any); ok {
		return arr, nil
	}
	if obj, ok := root.(map[string]any); ok {
		for _, k := range itemArrayKeys {
			switch v := obj[k].(type) {
			case []any:
				return v, nil
			case map[string]any:
				for _, k2 := range itemArrayKeys {
					if arr, ok := v[k2].([]any); ok {
						return arr, nil
					}
				}
			}
		}
	}
	return nil, errors.New("no item array found in response (set the itemsPath option)")
}

// lookupPath walks a dot path ("data.articles", "media.0.url").
func lookupPath(v any, path string) (any, bool) {
	cur := v
	for _, seg := range strings.Split(path, ".") {
		if seg == "" {
			continue
		}
		switch c := cur.(type) {
		case map[string]any:
			next, ok := c[seg]
			if !ok {
				return nil, false
			}
			cur = next
		case []any:
			i, err := strconv.Atoi(seg)
			if err != nil || i < 0 || i >= len(c) {
				return nil, false
			}
			cur = c[i]
		default:
			return nil, false
		}
	}
	return cur, true
}

// pick returns the override path's value, else the first non-empty fallback key
// (exact match first, then case-insensitive).
func pick(obj map[string]any, override string, keys ...string) any {
	if override = strings.TrimSpace(override); override != "" {
		if v, ok := lookupPath(obj, override); ok && !isEmptyValue(v) {
			return v
		}
	}
	for _, k := range keys {
		if v := obj[k]; !isEmptyValue(v) {
			return v
		}
	}
	for _, k := range keys {
		for name, v := range obj {
			if strings.EqualFold(name, k) && !isEmptyValue(v) {
				return v
			}
		}
	}
	return nil
}

func isEmptyValue(v any) bool {
	switch x := v.(type) {
	case nil:
		return true
	case string:
		return strings.TrimSpace(x) == ""
	case []any:
		return len(x) == 0
	case map[string]any:
		return len(x) == 0
	}
	return false
}

func asString(v any) string {
	switch x := v.(type) {
	case string:
		return strings.TrimSpace(x)
	case json.Number:
		return x.String()
	case map[string]any: // {"name": "BBC"} / {"url": "https://…"}
		for _, k := range []string{"name", "title", "url", "href", "src", "text", "value"} {
			if s := asString(x[k]); s != "" {
				return s
			}
		}
	case []any:
		for _, e := range x {
			if s := asString(e); s != "" {
				return s
			}
		}
	}
	return ""
}

func asStrings(v any) []string {
	var out []string
	switch x := v.(type) {
	case []any:
		for _, e := range x {
			if s := asString(e); s != "" {
				out = append(out, s)
			}
		}
	case string:
		for _, s := range strings.Split(x, ",") {
			if s = strings.TrimSpace(s); s != "" {
				out = append(out, s)
			}
		}
	}
	return out
}

func asFloat(v any) (float64, bool) {
	switch x := v.(type) {
	case json.Number:
		f, err := x.Float64()
		return f, err == nil
	case float64:
		return x, true
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(x), 64)
		return f, err == nil
	}
	return 0, false
}

func asTime(v any) time.Time {
	switch x := v.(type) {
	case string:
		if t, ok := parseTime(x); ok {
			return t
		}
	case json.Number:
		if f, err := x.Float64(); err == nil {
			if t, ok := unixTime(f); ok {
				return t
			}
		}
	}
	return time.Time{}
}
