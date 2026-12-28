// Package fetch has the HTTP and file helpers that news sources and trends share.
package fetch

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"time"
)

const (
	userAgent    = "VersusBot/0.1"
	maxFetchBody = 10 << 20 // 10 MB
)

// StatusError is a non-2xx answer from an upstream.
type StatusError struct {
	Code       int
	Status     string
	RetryAfter time.Duration // how long the upstream asked us to wait; 0 = not said
}

func (e *StatusError) Error() string { return "HTTP " + e.Status }

// Get fetches rawURL and returns the body and headers of a 2xx response; any
// other status is a *StatusError.
func Get(ctx context.Context, c *http.Client, rawURL string, headers map[string]string) ([]byte, http.Header, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, nil, err
	}
	if runtime.GOOS != "js" { // a browser sends its own, and many sites refuse pages that change it
		req.Header.Set("User-Agent", userAgent)
	}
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
