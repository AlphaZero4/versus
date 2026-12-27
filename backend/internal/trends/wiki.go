package trends

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode"

	"versus/internal/sources"
)

const (
	wikiTTL       = time.Hour // pageviews are published once a day
	wikiCacheMax  = 500
	wikiRetry     = 1500 * time.Millisecond
	spikeWindow   = 7 // days of history a day is compared with
	topLimit      = 200
	minSpikeViews = 100
)

// scripts maps a query's writing system to the Wikipedia to search; default English.
var scripts = []struct {
	table *unicode.RangeTable
	lang  string
}{
	{unicode.Devanagari, "hi"}, {unicode.Telugu, "te"}, {unicode.Tamil, "ta"}, {unicode.Kannada, "kn"},
	{unicode.Malayalam, "ml"}, {unicode.Bengali, "bn"}, {unicode.Gujarati, "gu"}, {unicode.Gurmukhi, "pa"},
	{unicode.Hiragana, "ja"}, {unicode.Katakana, "ja"}, {unicode.Hangul, "ko"}, {unicode.Arabic, "ar"},
	{unicode.Cyrillic, "ru"}, {unicode.Greek, "el"}, {unicode.Hebrew, "he"}, {unicode.Thai, "th"}, {unicode.Han, "zh"},
}

func detectLang(q string) string {
	for _, s := range scripts {
		for _, r := range q {
			if unicode.Is(s.table, r) {
				return s.lang
			}
		}
	}
	return "en"
}

// Match is a Wikipedia article matching a search.
type Match struct {
	Title       string `json:"title"`
	Description string `json:"description"`
}

// Point is one day of page views.
type Point struct {
	Date  string  `json:"date"` // YYYY-MM-DD (UTC)
	Views int     `json:"views"`
	Spike bool    `json:"spike"`
	Ratio float64 `json:"ratio"` // views ÷ average of the previous 7 days (0 = unknown)
}

// Interest is returned by GET /api/trends/interest.
type Interest struct {
	Query   string  `json:"query"`
	Lang    string  `json:"lang"`
	Title   string  `json:"title"` // article the series belongs to; "" = nothing found
	URL     string  `json:"url"`
	Matches []Match `json:"matches"`
	Points  []Point `json:"points"`
}

// TopItem is one of a country's most-read articles.
type TopItem struct {
	Title string  `json:"title"`
	Lang  string  `json:"lang"`
	URL   string  `json:"url"`
	Views int     `json:"views"`
	Ratio float64 `json:"ratio"` // views ÷ the day before; 0 = unknown
	New   bool    `json:"new"`   // not on the previous day's list, so ratio is a lower bound
}

// Top is returned by GET /api/trends/top.
type Top struct {
	Country string    `json:"country"`
	Date    string    `json:"date"` // "" = Wikimedia publishes nothing for this country
	Items   []TopItem `json:"items"`
}

type cached struct {
	body []byte
	err  error
	at   time.Time
}

// statusCode returns the upstream HTTP status behind err, or 0.
func statusCode(err error) int {
	var se *sources.StatusError
	if errors.As(err, &se) {
		return se.Code
	}
	return 0
}

func isNotFound(err error) bool { return statusCode(err) == http.StatusNotFound }

// wikiGet fetches and caches a URL. "Not found" is an answer and is cached; other errors are not.
func (s *Service) wikiGet(ctx context.Context, u string, v any) error {
	c, ok := s.wikiCached(u)
	if !ok {
		var err error
		if c, err = s.wikiFetch(ctx, u); err != nil {
			return err
		}
	}
	if c.err != nil {
		return c.err
	}
	return json.Unmarshal(c.body, v)
}

func (s *Service) wikiCached(u string) (cached, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, ok := s.wiki[u]
	return c, ok && time.Since(c.at) <= wikiTTL
}

func (s *Service) wikiFetch(ctx context.Context, u string) (cached, error) {
	s.wikiMu.Lock() // one request at a time, as Wikimedia asks of API clients
	defer s.wikiMu.Unlock()
	if c, ok := s.wikiCached(u); ok { // fetched by someone else while we waited
		return c, nil
	}
	body, err := sources.HTTPGet(ctx, s.client, u, nil)
	if statusCode(err) == http.StatusTooManyRequests {
		select {
		case <-time.After(wikiRetry):
		case <-ctx.Done():
		}
		body, err = sources.HTTPGet(ctx, s.client, u, nil)
	}
	if err != nil && !isNotFound(err) {
		return cached{}, err
	}
	c := cached{body, err, time.Now()}
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.wiki) >= wikiCacheMax { // shortcut: clears everything when full, use an LRU if traffic grows
		s.wiki = map[string]cached{}
	}
	s.wiki[u] = c
	return c, nil
}

func (s *Service) wikipedia(lang string) string {
	return strings.Replace(s.wikiBase, "{lang}", lang, 1)
}

func articleURL(lang, title string) string {
	return "https://" + lang + ".wikipedia.org/wiki/" + url.PathEscape(strings.ReplaceAll(title, " ", "_"))
}

// Interest finds the article for q (or uses title) and returns its daily views with spikes marked.
// lang is the Wikipedia to use; "" guesses it from q's writing system.
func (s *Service) Interest(ctx context.Context, q, title, lang string, days int, now time.Time) (Interest, error) {
	if lang == "" {
		lang = detectLang(q)
	}
	out := Interest{Query: q, Lang: lang, Matches: []Match{}, Points: []Point{}}
	var found struct {
		Pages []Match `json:"pages"`
	}
	if err := s.wikiGet(ctx, s.wikipedia(lang)+"/w/rest.php/v1/search/page?limit=6&q="+url.QueryEscape(q), &found); err != nil && !isNotFound(err) {
		return out, err
	}
	out.Matches = append(out.Matches, found.Pages...)
	if title == "" {
		if len(out.Matches) == 0 {
			return out, nil
		}
		title = out.Matches[0].Title
	}
	out.Title, out.URL = title, articleURL(lang, title)

	end := now.UTC().AddDate(0, 0, -1)
	start := end.AddDate(0, 0, -(days - 1 + spikeWindow)) // extra days give the first point a baseline
	var views struct {
		Items []struct {
			Timestamp string `json:"timestamp"` // YYYYMMDD00
			Views     int    `json:"views"`
		} `json:"items"`
	}
	err := s.wikiGet(ctx, s.metricsBase+"/pageviews/per-article/"+lang+".wikipedia/all-access/user/"+
		url.PathEscape(strings.ReplaceAll(title, " ", "_"))+"/daily/"+start.Format("20060102")+"/"+end.Format("20060102"), &views)
	if isNotFound(err) {
		return out, nil // article exists but has no recorded views
	}
	if err != nil {
		return out, err
	}
	byDay := map[string]int{}
	last := ""
	for _, it := range views.Items {
		if len(it.Timestamp) >= 8 {
			last = it.Timestamp[:8]
			byDay[last] = it.Views
		}
	}
	var all []Point
	for d := start; !d.After(end) && d.Format("20060102") <= last; d = d.AddDate(0, 0, 1) { // missing days count as 0
		all = append(all, Point{Date: d.Format("2006-01-02"), Views: byDay[d.Format("20060102")]})
	}
	markSpikes(all)
	if len(all) > spikeWindow {
		out.Points = all[spikeWindow:]
	}
	return out, nil
}

// markSpikes flags days well above the previous week: over 1.5x its average and
// more than 3 standard deviations from it.
func markSpikes(pts []Point) {
	for i := spikeWindow; i < len(pts); i++ {
		sum, sq := 0.0, 0.0
		for _, p := range pts[i-spikeWindow : i] {
			sum += float64(p.Views)
		}
		mean := sum / spikeWindow
		for _, p := range pts[i-spikeWindow : i] {
			sq += (float64(p.Views) - mean) * (float64(p.Views) - mean)
		}
		v := float64(pts[i].Views)
		if mean > 0 {
			pts[i].Ratio = math.Round(v/mean*100) / 100
		}
		pts[i].Spike = v >= minSpikeViews && v > 1.5*mean && v > mean+3*math.Sqrt(sq/spikeWindow)
	}
}

var (
	// "Special:Search" is a site page; "Avengers:_Doomsday" and "3:10_to_Yuma" are articles.
	reNamespace = regexp.MustCompile(`:[^_\d]`)
	reSkip      = regexp.MustCompile(`(?i)^(\..*|-|xxx)$|(^|_)(porn(o|hub|ography|ographic)?|xnxx|xvideos|xhamster)(_|\.|$)`)

	// Main pages that are not in a namespace. Everyone lands on them, so they would top every list.
	mainPages = func() map[string]bool {
		m := map[string]bool{}
		for _, t := range strings.Split("Main_Page|मुखपृष्ठ|మొదటి_పేజీ|முதற்பக்கம்|പ്രധാന_താൾ|প্রধান_পাতা|મુખપૃષ્ઠ|ਮੁੱਖ_ਸਫ਼ਾ|ಮುಖ್ಯ_ಪುಟ|"+
			"صفحۂ_اول|صفحهٔ_اصلی|الصفحة_الرئيسة|الصفحة_الرئيسية|עמוד_ראשי|メインページ|หน้าหลัก|Trang_Chính|Halaman_Utama|Laman_Utama|"+
			"Заглавная_страница|Головна_сторінка|Начална_страница|Главна_страна|Hoofdpagina|Pagina_principale|Pagina_principală|"+
			"Anasayfa|Forside|Portada|Hlavní_strana|Hlavná_stránka|Kezdőlap|Glavna_stranica|Glavna_stran|Esileht|Pagrindinis_puslapis", "|") {
			m[t] = true
		}
		return m
	}()
)

type topDay struct {
	Items []struct {
		Articles []struct {
			Article string `json:"article"`
			Project string `json:"project"`
			Views   int    `json:"views_ceil"`
		} `json:"articles"`
	} `json:"items"`
}

// Top returns a country's most-read articles on the latest published day, compared with the day before.
func (s *Service) Top(ctx context.Context, country string, now time.Time) (Top, error) {
	out := Top{Country: country, Items: []TopItem{}}
	day := func(d time.Time) (topDay, error) {
		var t topDay
		err := s.wikiGet(ctx, s.metricsBase+"/pageviews/top-per-country/"+country+"/all-access/"+d.Format("2006/01/02"), &t)
		if err == nil && len(t.Items) == 0 {
			err = &sources.StatusError{Code: http.StatusNotFound, Status: "404 Not Found"}
		}
		return t, err
	}
	var cur topDay
	var date time.Time
	for back := 1; back <= 3; back++ { // yesterday's list can be hours late
		date = now.UTC().AddDate(0, 0, -back)
		t, err := day(date)
		if err == nil {
			cur = t
			break
		}
		if !isNotFound(err) {
			return out, err
		}
	}
	if len(cur.Items) == 0 {
		return out, nil
	}
	out.Date = date.Format("2006-01-02")
	prev, least := map[string]int{}, 0 // least = the fewest views that made the previous day's list
	if p, err := day(date.AddDate(0, 0, -1)); err == nil {
		for _, a := range p.Items[0].Articles {
			prev[a.Project+"/"+a.Article] = a.Views
			if least == 0 || a.Views < least {
				least = a.Views
			}
		}
	} else if !isNotFound(err) {
		return out, err
	}
	for _, a := range cur.Items[0].Articles {
		lang, ok := strings.CutSuffix(a.Project, ".wikipedia")
		if !ok || reNamespace.MatchString(a.Article) || reSkip.MatchString(a.Article) || mainPages[a.Article] {
			continue
		}
		it := TopItem{Title: strings.ReplaceAll(a.Article, "_", " "), Lang: lang, URL: articleURL(lang, a.Article), Views: a.Views}
		before := prev[a.Project+"/"+a.Article]
		if before == 0 && least > 0 {
			before, it.New = least, true
		}
		if before > 0 {
			it.Ratio = math.Round(float64(a.Views)/float64(before)*100) / 100
		}
		if out.Items = append(out.Items, it); len(out.Items) == topLimit {
			break
		}
	}
	return out, nil
}
