package trends

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func feed(traffic string, at time.Time) string {
	return `<rss xmlns:ht="https://trends.google.com/trending/rss"><channel><item><title>gold price</title>
<ht:approx_traffic>` + traffic + `</ht:approx_traffic><pubDate>` + at.Format(time.RFC1123Z) + `</pubDate>
<ht:news_item><ht:news_item_title>Gold up</ht:news_item_title><ht:news_item_url>https://example.com/a</ht:news_item_url><ht:news_item_source>Ex</ht:news_item_source></ht:news_item>
<ht:news_item><ht:news_item_title>bad</ht:news_item_title><ht:news_item_url>javascript:alert(1)</ht:news_item_url></ht:news_item>
</item></channel></rss>`
}

func newTest(t *testing.T, h http.HandlerFunc) *Service {
	return newTestAt(t, "", h)
}

func newTestAt(t *testing.T, path string, h http.HandlerFunc) *Service {
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	s := New(path)
	s.googleBase, s.wikiBase, s.metricsBase = srv.URL, srv.URL, srv.URL
	return s
}

func TestLiveCachesTracksVolumeAndSurvivesFailure(t *testing.T) {
	body, status, calls := feed("200+", time.Now()), 200, 0
	s := newTest(t, func(w http.ResponseWriter, _ *http.Request) {
		calls++
		w.WriteHeader(status)
		fmt.Fprint(w, body)
	})
	loc, _ := findLocation("501")
	get := func() Live {
		t.Helper()
		l, err := s.Live(context.Background(), loc)
		if err != nil || len(l.Topics) != 1 {
			t.Fatalf("live = %+v, %v", l, err)
		}
		return l
	}
	expire := func() { s.live["501"].triedAt = time.Time{} }

	if l := get(); l.Topics[0].Traffic != 200 || l.Topics[0].First != 200 || len(l.Topics[0].News) != 1 {
		t.Fatalf("first = %+v", l.Topics[0])
	}
	if get(); calls != 1 {
		t.Fatalf("calls = %d, want 1 (cached)", calls)
	}
	body = feed("5K+", time.Now())
	expire()
	if tp := get().Topics[0]; tp.Traffic != 5000 || tp.First != 200 {
		t.Fatalf("after growth = %+v", tp)
	}
	status = 500
	expire()
	if !get().Stale {
		t.Fatal("want old topics marked stale after a failed refresh")
	}
	s.live["501"].topics["gold price"].StartedAt = time.Now().Add(-25 * time.Hour)
	if l, err := s.Live(context.Background(), loc); err == nil {
		t.Fatalf("a 25h-old topic outlived the 24h window while refreshes fail: %+v", l)
	}
}

func TestStateSurvivesRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "data", "trends.json")
	status, calls := 200, 0
	h := func(w http.ResponseWriter, _ *http.Request) {
		calls++
		w.WriteHeader(status)
		fmt.Fprint(w, feed("200+", time.Now()))
	}
	in, _ := findLocation("IN")
	us, _ := findLocation("US")
	s := newTestAt(t, path, h)
	if _, err := s.Live(context.Background(), in); err != nil {
		t.Fatal(err)
	}
	status = 429
	if _, err := s.Live(context.Background(), us); err == nil {
		t.Fatal("want a refusal")
	}

	s = newTestAt(t, path, h)
	if l, err := s.Live(context.Background(), in); err != nil || len(l.Topics) != 1 || l.Stale {
		t.Errorf("topics after a restart = %+v, %v", l, err)
	}
	var limited *limitedError
	if _, err := s.Live(context.Background(), us); !errors.As(err, &limited) || calls != 2 {
		t.Errorf("err = %v, calls = %d: a restart must not ask Google again during the cool-off", err, calls)
	}
}

func TestRefreshFollowed(t *testing.T) {
	var asked []string
	s := newTest(t, func(w http.ResponseWriter, r *http.Request) {
		asked = append(asked, r.URL.Query().Get("geo"))
		fmt.Fprint(w, feed("200+", time.Now()))
	})
	s.saved.Viewed = map[string]time.Time{"GB": time.Now(), "FR": time.Now().Add(-25 * time.Hour)}
	s.refreshFollowed(context.Background())
	if len(asked) != 1 || asked[0] != "GB" || len(s.saved.Viewed) != 1 {
		t.Errorf("asked %v, still following %v; want only the location viewed in the last 24h", asked, s.saved.Viewed)
	}
	if followEvery <= liveTTL {
		t.Error("background rounds must be further apart than the cache time, or every other one does nothing")
	}
}

func TestGoogleLimitStopsAllRequests(t *testing.T) {
	calls := 0
	s := newTest(t, func(w http.ResponseWriter, _ *http.Request) { calls++; w.WriteHeader(429) })
	for _, code := range []string{"IN", "US", "501"} {
		loc, _ := findLocation(code)
		_, err := s.Live(context.Background(), loc)
		var limited *limitedError
		if !errors.As(err, &limited) {
			t.Fatalf("%s: err = %v, want limitedError", code, err)
		}
	}
	if calls != 1 {
		t.Fatalf("calls = %d, want 1: a refusal must pause every location", calls)
	}
	s.saved.CoolUntil = time.Now().Add(-time.Second)
	if _, err := s.googleGet(context.Background(), s.googleBase); err == nil || s.saved.CoolOff != 2*minCoolOff {
		t.Fatalf("second refusal: err %v, cool-off %v, want it doubled", err, s.saved.CoolOff)
	}
}

func TestWikiRetriesOnceWhenLimited(t *testing.T) {
	calls := 0
	s := newTest(t, func(w http.ResponseWriter, _ *http.Request) {
		if calls++; calls == 1 {
			w.WriteHeader(429)
			return
		}
		fmt.Fprint(w, `{"pages":[]}`)
	})
	if _, err := s.Interest(context.Background(), "gold", "", "", 30, time.Now()); err != nil || calls != 2 {
		t.Fatalf("err = %v, calls = %d", err, calls)
	}
}

func TestWikiSharesConcurrentRequests(t *testing.T) {
	var calls atomic.Int32
	s := newTest(t, func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		time.Sleep(20 * time.Millisecond)
		fmt.Fprint(w, `{"pages":[]}`)
	})
	var wg sync.WaitGroup
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := s.Interest(context.Background(), "gold", "", "", 30, time.Now()); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if n := calls.Load(); n != 1 {
		t.Errorf("%d requests for the same URL, want 1", n)
	}
}

func TestInterestUsesGivenLanguageAndTitle(t *testing.T) {
	var paths []string
	s := newTest(t, func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.Path)
		fmt.Fprint(w, `{}`)
	})
	s.wikiBase += "/{lang}"
	got, err := s.Interest(context.Background(), "Judith Lefeber", "Judith Lefeber", "de", 30, time.Now())
	if err != nil || got.Lang != "de" || !strings.HasPrefix(got.URL, "https://de.wikipedia.org/") || len(paths) != 2 ||
		!strings.HasPrefix(paths[0], "/de/") || !strings.Contains(paths[1], "/de.wikipedia/all-access/user/Judith_Lefeber/") {
		t.Errorf("interest = %+v, %v; asked %v", got, err, paths)
	}
}

func TestParseTraffic(t *testing.T) {
	for in, want := range map[string]int{"200+": 200, "5,000+": 5000, "20K+": 20000, "1M+": 1000000, "": 0, "x": 0} {
		if got := parseTraffic(in); got != want {
			t.Errorf("parseTraffic(%q) = %d, want %d", in, got, want)
		}
	}
}

func TestInterestMarksSpikeAndFillsGaps(t *testing.T) {
	now := time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)
	s := newTest(t, func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "/search/page") {
			fmt.Fprint(w, `{"pages":[{"title":"Gold","description":"Metal"}]}`)
			return
		}
		var items []string
		for i := 37; i >= 1; i-- {
			if i == 20 { // gap
				continue
			}
			v := 1000 + i%3
			if i == 2 {
				v = 9000
			}
			items = append(items, fmt.Sprintf(`{"timestamp":"%s00","views":%d}`, now.AddDate(0, 0, -i).Format("20060102"), v))
		}
		fmt.Fprintf(w, `{"items":[%s]}`, strings.Join(items, ","))
	})
	got, err := s.Interest(context.Background(), "gold", "", "", 30, now)
	if err != nil || got.Title != "Gold" || len(got.Points) != 30 {
		t.Fatalf("interest = %q, %d points, %v", got.Title, len(got.Points), err)
	}
	for _, p := range got.Points {
		if p.Spike != (p.Date == "2026-12-25") {
			t.Errorf("%s spike = %v (views %d)", p.Date, p.Spike, p.Views)
		}
		if p.Date == "2026-12-07" && p.Views != 0 {
			t.Errorf("gap day = %d, want 0", p.Views)
		}
	}
}

func TestTopFallsBackADayAndFilters(t *testing.T) {
	now := time.Date(2026, 12, 27, 1, 0, 0, 0, time.UTC)
	s := newTest(t, func(w http.ResponseWriter, r *http.Request) {
		row := func(a, p string, v int) string {
			return fmt.Sprintf(`{"article":%q,"project":%q,"views_ceil":%d}`, a, p, v)
		}
		var rows []string
		switch {
		case strings.HasSuffix(r.URL.Path, "/US/all-access/2026/12/25"):
			rows = []string{row("Main_Page", "en.wikipedia", 9), row("Special:Search", "en.wikipedia", 9), row(".xxx", "en.wikipedia", 9),
				row("メインページ", "ja.wikipedia", 9), row("Pornhub", "en.wikipedia", 9), row("X", "en.wiktionary", 9),
				row("Avengers:_Doomsday", "en.wikipedia", 3000), row("New_Topic", "en.wikipedia", 200),
				row("Super_Bowl_XXXIV", "en.wikipedia", 90), row("Siriporn", "en.wikipedia", 80), row("3:10_to_Yuma_(2007_film)", "en.wikipedia", 70)}
		case strings.HasSuffix(r.URL.Path, "/US/all-access/2026/12/24"):
			rows = []string{row("Avengers:_Doomsday", "en.wikipedia", 1000), row("Other", "en.wikipedia", 50)}
		default:
			w.WriteHeader(404)
			return
		}
		fmt.Fprintf(w, `{"items":[{"articles":[%s]}]}`, strings.Join(rows, ","))
	})
	got, err := s.Top(context.Background(), "US", now)
	if err != nil || got.Date != "2026-12-25" || len(got.Items) != 5 {
		t.Fatalf("top = %+v, %v", got, err)
	}
	if a := got.Items[0]; a.Title != "Avengers: Doomsday" || a.Ratio != 3 || a.New {
		t.Errorf("first = %+v", a)
	}
	if a := got.Items[1]; !a.New || a.Ratio != 4 {
		t.Errorf("new topic = %+v, want it compared with the previous day's least-read article (200/50)", a)
	}
}

func TestHandlersRejectBadInput(t *testing.T) {
	s := newTest(t, func(http.ResponseWriter, *http.Request) { t.Error("upstream must not be called") })
	mux := http.NewServeMux()
	s.RegisterRoutes(mux)
	for _, u := range []string{"/api/trends/live?geo=../x", "/api/trends/top?geo=XX", "/api/trends/interest", "/api/trends/interest?q=a&days=9999", "/api/trends/interest?q=a&lang=evil.com/"} {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest("GET", u, nil))
		if rec.Code != http.StatusBadRequest {
			t.Errorf("%s = %d, want 400", u, rec.Code)
		}
	}
}

func TestLocationsAndLang(t *testing.T) {
	seen := map[string]bool{}
	for _, l := range locations {
		if seen[l.Code] || l.Name == "" || len(l.country()) != 2 {
			t.Errorf("bad location %+v", l)
		}
		seen[l.Code] = true
	}
	for q, want := range map[string]string{"bitcoin": "en", "पाकिस्तान": "hi", "ఈనాడు": "te", "横浜流星": "zh", "ドジャース 大谷": "ja"} {
		if got := detectLang(q); got != want {
			t.Errorf("detectLang(%q) = %s, want %s", q, got, want)
		}
	}
}
