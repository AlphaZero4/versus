package api

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestOnlyThisComputer(t *testing.T) {
	h := WithMiddleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) }))
	for _, tc := range []struct {
		name, host, origin, site string
		want                     int
	}{
		{"curl or a scraper", "localhost:8787", "", "", 200},
		{"the Versus page", "127.0.0.1:8787", "http://localhost:5173", "same-origin", 200},
		{"IPv6", "[::1]:8787", "http://[::1]:5173", "", 200},
		{"another website", "localhost:8787", "https://evil.example", "cross-site", 403},
		{"a sandboxed page", "localhost:8787", "null", "", 403},
		{"an image on another website", "localhost:8787", "", "cross-site", 403},
		{"a name that points to 127.0.0.1", "evil.example:8787", "http://evil.example:8787", "same-origin", 403},
		{"a lookalike name", "localhost.evil.example", "", "", 403},
	} {
		r := httptest.NewRequest("POST", "/api/markets/x/vote", nil)
		r.Host = tc.host
		r.Header.Set("Origin", tc.origin)
		r.Header.Set("Sec-Fetch-Site", tc.site)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != tc.want {
			t.Errorf("%s: %d, want %d", tc.name, w.Code, tc.want)
		}
	}
}
