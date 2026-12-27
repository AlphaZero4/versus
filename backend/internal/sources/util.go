package sources

import (
	"context"
	"errors"
	"fmt"
	"html"
	"io"
	"math"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

const (
	userAgent    = "VersusBot/0.1"
	httpTimeout  = 15 * time.Second
	maxFetchBody = 10 << 20 // 10 MB
)

// StatusError is a non-2xx answer from an upstream.
type StatusError struct {
	Code       int
	Status     string
	RetryAfter time.Duration // how long the upstream asked us to wait; 0 = not said
}

func (e *StatusError) Error() string { return "HTTP " + e.Status }

// HTTPGet fetches rawURL and returns the body of a 2xx response; any other
// status is a *StatusError.
func HTTPGet(ctx context.Context, c *http.Client, rawURL string, headers map[string]string) ([]byte, error) {
	body, _, err := httpGet(ctx, c, rawURL, headers)
	return body, err
}

// feedCache holds every feed's last answer (URL and credentials -> cachedFeed).
var feedCache sync.Map

type cachedFeed struct {
	etag, modified string
	body           []byte
}

// getFeed is HTTPGet for feeds that are polled: when nothing changed, the site
// can answer with an empty "304 Not Modified" instead of sending the file again.
func getFeed(ctx context.Context, c *http.Client, rawURL string, headers map[string]string) ([]byte, error) {
	key := rawURL + "\n" + headers["Authorization"]
	var old cachedFeed
	if v, ok := feedCache.Load(key); ok {
		old = v.(cachedFeed)
	}
	headers["If-None-Match"], headers["If-Modified-Since"] = old.etag, old.modified
	body, h, err := httpGet(ctx, c, rawURL, headers)
	var se *StatusError
	if errors.As(err, &se) && se.Code == http.StatusNotModified && old.body != nil {
		return old.body, nil
	}
	if err != nil {
		return nil, err
	}
	if n := (cachedFeed{h.Get("ETag"), h.Get("Last-Modified"), body}); n.etag != "" || n.modified != "" {
		feedCache.Store(key, n)
	}
	return body, nil
}

func httpGet(ctx context.Context, c *http.Client, rawURL string, headers map[string]string) ([]byte, http.Header, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, nil, err
	}
	req.Header.Set("User-Agent", userAgent)
	for k, v := range headers {
		if v != "" {
			req.Header.Set(k, v)
		}
	}
	resp, err := c.Do(req)
	if err != nil {
		return nil, nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
		return nil, nil, &StatusError{resp.StatusCode, resp.Status, retryAfter(resp.Header.Get("Retry-After"), time.Now())}
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxFetchBody+1))
	if err != nil {
		return nil, nil, err
	}
	if len(body) > maxFetchBody {
		return nil, nil, fmt.Errorf("response larger than %d MB", maxFetchBody>>20)
	}
	return body, resp.Header, nil
}

// retryAfter reads a Retry-After header: seconds, or a date.
func retryAfter(v string, now time.Time) time.Duration {
	if sec, err := strconv.Atoi(v); err == nil {
		return time.Duration(min(max(sec, 0), 86400)) * time.Second
	}
	if t, err := http.ParseTime(v); err == nil {
		return min(max(t.Sub(now), 0), 24*time.Hour)
	}
	return 0
}

// WriteFile replaces path atomically (temp file + rename), creating its folder
// if needed. Only the owner can read it: sources may hold API keys.
func WriteFile(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, "."+filepath.Base(path)+"-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name()) // no-op after a successful rename
	_, err = tmp.Write(data)
	if err := errors.Join(err, tmp.Close()); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

// requireHTTPURL validates a pull source's URL.
func requireHTTPURL(raw string) error {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return errors.New("url is required")
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return fmt.Errorf("url must be an absolute http(s) URL, got %q", raw)
	}
	return nil
}

// safeURL resolves raw against base and returns it only if it is http(s);
// anything else (javascript:, data:, garbage) becomes "".
func safeURL(raw, base string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	if !u.IsAbs() && base != "" {
		b, err := url.Parse(base)
		if err != nil {
			return ""
		}
		u = b.ResolveReference(u)
	}
	if (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return ""
	}
	return u.String()
}

var (
	reScriptStyle = regexp.MustCompile(`(?is)<(script|style)\b[^>]*>.*?</(script|style)\s*>`)
	reTag         = regexp.MustCompile(`<[a-zA-Z/!?][^>]*>`)
	reSpaces      = regexp.MustCompile(`\s+`)
	reImgSrc      = regexp.MustCompile(`(?i)<img\b[^>]*?\bsrc\s*=\s*["']([^"']+)["']`)
)

// Inline tags are removed without adding a space ("<b>fast</b>." -> "fast.").
var inlineTags = map[string]bool{
	"a": true, "b": true, "i": true, "u": true, "s": true, "em": true, "strong": true,
	"span": true, "small": true, "sup": true, "sub": true, "code": true, "mark": true,
	"abbr": true, "font": true, "cite": true, "q": true, "strike": true, "del": true,
	"ins": true, "time": true,
}

func replaceTag(tag string) string {
	name := strings.TrimLeft(tag[1:], "/!?")
	end := 0
	for end < len(name) && (name[end] >= 'a' && name[end] <= 'z' || name[end] >= 'A' && name[end] <= 'Z' || name[end] >= '0' && name[end] <= '9') {
		end++
	}
	if inlineTags[strings.ToLower(name[:end])] {
		return ""
	}
	return " "
}

// cleanText strips HTML, decodes entities and collapses whitespace.
func cleanText(s string) string {
	if s == "" {
		return ""
	}
	strip := func(s string) string {
		s = reScriptStyle.ReplaceAllString(s, " ")
		return reTag.ReplaceAllStringFunc(s, replaceTag)
	}
	s = html.UnescapeString(strip(s))
	if strings.ContainsRune(s, '<') { // escaped markup (&lt;p&gt;) only becomes a tag after unescaping
		s = strip(s)
	}
	s = strings.ReplaceAll(s, " ", " ")
	return strings.TrimSpace(reSpaces.ReplaceAllString(s, " "))
}

// firstClean returns the first value that is non-empty after cleanText. Some feeds send the word "null".
func firstClean(vals ...string) string {
	for _, v := range vals {
		if c := cleanText(v); c != "" && c != "null" {
			return c
		}
	}
	return ""
}

// truncate shortens s to at most max runes, preferring a word boundary.
func truncate(s string, max int) string {
	if utf8.RuneCountInString(s) <= max {
		return s
	}
	cut := string([]rune(s)[:max-1])
	if i := strings.LastIndexByte(cut, ' '); i > len(cut)/2 {
		cut = cut[:i]
	}
	return strings.TrimRight(cut, " ,;:.-–—") + "…"
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v = strings.TrimSpace(v); v != "" {
			return v
		}
	}
	return ""
}

var timeLayouts = []string{
	time.RFC3339Nano,
	"2006-01-02T15:04:05Z0700",
	"2006-01-02T15:04:05",
	"2006-01-02 15:04:05Z07:00",
	"2006-01-02 15:04:05 -0700",
	"2006-01-02 15:04:05",
	"20060102T150405Z", // GDELT
	"2 Jan 2006 15:04:05 -0700",
	"2 Jan 2006 15:04 -0700",
	"2 Jan 2006 15:04:05 MST",
	"2 Jan 2006 15:04:05",
	"2 Jan, 2006 -0700", // SEBI
	"2 January 2006 15:04:05 -0700",
	"Jan 2, 2006 15:04:05",
	"January 2, 2006 3:04 PM",
	"January 2, 2006",
	"Jan 2, 2006",
	time.UnixDate,
	time.RubyDate,
	time.ANSIC,
	"2006-01-02",
}

// Go ignores the offset of unknown zone abbreviations, so map the common ones.
var zoneOffsets = map[string]string{
	"GMT": "+0000", "UT": "+0000", "UTC": "+0000", "Z": "+0000",
	"EST": "-0500", "EDT": "-0400", "CST": "-0600", "CDT": "-0500",
	"MST": "-0700", "MDT": "-0600", "PST": "-0800", "PDT": "-0700",
	"BST": "+0100", "CET": "+0100", "CEST": "+0200", "IST": "+0530", "JST": "+0900",
	"AEST": "+1000", "AEDT": "+1100",
}

// parseTime understands RFC 822/1123 (RSS), RFC 3339 (Atom/JSON), a few
// human formats and unix seconds/milliseconds. Results are UTC.
func parseTime(s string) (time.Time, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}, false
	}
	if i := strings.IndexByte(s, ','); i > 0 && i <= 9 && isLetters(s[:i]) { // "Mon, " / "Monday, "
		s = strings.TrimSpace(s[i+1:])
	}
	if i := strings.LastIndexByte(s, ' '); i > 0 {
		if off, ok := zoneOffsets[strings.ToUpper(s[i+1:])]; ok {
			s = s[:i] + " " + off
		}
	}
	for _, layout := range timeLayouts {
		if t, err := time.Parse(layout, s); err == nil {
			return t.UTC(), true
		}
	}
	if f, err := strconv.ParseFloat(s, 64); err == nil {
		return unixTime(f)
	}
	return time.Time{}, false
}

// unixTime accepts seconds or milliseconds since the epoch (>= 2001).
func unixTime(f float64) (time.Time, bool) {
	switch {
	case f >= 1e12:
		return time.UnixMilli(int64(f)).UTC(), true
	case f >= 1e9:
		return time.Unix(int64(f), 0).UTC(), true
	}
	return time.Time{}, false
}

func isLetters(s string) bool {
	for _, r := range s {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z') {
			return false
		}
	}
	return s != ""
}

func clamp(x, lo, hi float64) float64 { return math.Max(lo, math.Min(hi, x)) }

func round2(x float64) float64 { return math.Round(x*100) / 100 }
