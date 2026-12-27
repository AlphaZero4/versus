package sources

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"versus/internal/model"
)

const rssSample = `<?xml version="1.0" encoding="UTF-8"?>
<rss version="2.0" xmlns:media="http://search.yahoo.com/mrss/" xmlns:atom="http://www.w3.org/2005/Atom" xmlns:dc="http://purl.org/dc/elements/1.1/">
<channel>
  <title>Example</title>
  <atom:link href="https://example.com/feed" rel="self" type="application/rss+xml"/>
  <item>
    <title>Bitcoin &amp; Ether rally as Fed signals cuts</title>
    <link>https://example.com/a</link>
    <atom:link href="https://example.com/amp/a" rel="amphtml"/>
    <description><![CDATA[<p>Crypto markets <b>surged</b> on Tuesday&nbsp;after&#8230;</p><img src="https://example.com/inline.jpg">]]></description>
    <pubDate>Tue, 04 Nov 2026 14:30:00 EST</pubDate>
    <media:content url="https://example.com/a.jpg" medium="image"/>
    <category>Markets</category>
  </item>
  <item>
    <title>Second</title>
    <guid isPermaLink="true">https://example.com/b</guid>
    <description>Plain &lt;i&gt;escaped&lt;/i&gt; html</description>
    <dc:date>2026-11-03T08:00:00Z</dc:date>
    <enclosure url="https://example.com/b.png" type="image/png" length="1"/>
  </item>
</channel>
</rss>`

const atomSample = `<?xml version="1.0" encoding="utf-8"?>
<feed xmlns="http://www.w3.org/2005/Atom" xmlns:media="http://search.yahoo.com/mrss/">
  <title>The Example</title>
  <entry>
    <title type="html">Apple unveils new iPhone</title>
    <link rel="alternate" type="text/html" href="https://example.com/apple"/>
    <id>tag:example.com,2026:1</id>
    <published>2026-11-04T10:00:00-05:00</published>
    <updated>2026-11-04T12:00:00-05:00</updated>
    <summary type="html">&lt;p&gt;The new phone is &lt;b&gt;faster&lt;/b&gt;.&lt;/p&gt;</summary>
    <content type="html">&lt;figure&gt;&lt;img src="https://example.com/hero.jpg"/&gt;&lt;/figure&gt;&lt;p&gt;Long body&lt;/p&gt;</content>
  </entry>
  <entry>
    <title>Relative link entry</title>
    <link href="/posts/2"/>
    <updated>2026-11-03T09:00:00Z</updated>
    <media:thumbnail url="https://example.com/t2.jpg"/>
  </entry>
</feed>`

const rdfSample = `<?xml version="1.0"?>
<rdf:RDF xmlns:rdf="http://www.w3.org/1999/02/22-rdf-syntax-ns#" xmlns="http://purl.org/rss/1.0/" xmlns:dc="http://purl.org/dc/elements/1.1/">
  <channel rdf:about="https://example.com/"><title>RDF</title></channel>
  <item rdf:about="https://example.com/r1">
    <title>RDF item</title>
    <link>https://example.com/r1</link>
    <dc:date>2026-11-01T00:00:00Z</dc:date>
  </item>
</rdf:RDF>`

func eq(t *testing.T, what string, got, want any) {
	t.Helper()
	if got != want {
		t.Errorf("%s = %#v, want %#v", what, got, want)
	}
}

func TestParseRSS(t *testing.T) {
	items, err := parseFeed([]byte(rssSample), "https://example.com/feed.xml")
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 2 {
		t.Fatalf("got %d items, want 2", len(items))
	}
	a := items[0]
	eq(t, "title", a.Title, "Bitcoin & Ether rally as Fed signals cuts")
	eq(t, "url", a.URL, "https://example.com/a")
	eq(t, "summary", a.Summary, "Crypto markets surged on Tuesday after…")
	eq(t, "image", a.ImageURL, "https://example.com/a.jpg")
	eq(t, "category", a.Category, "Stocks")
	eq(t, "publishedAt", a.PublishedAt, time.Date(2026, 11, 4, 19, 30, 0, 0, time.UTC))

	b := items[1]
	eq(t, "url (guid)", b.URL, "https://example.com/b")
	eq(t, "summary", b.Summary, "Plain escaped html")
	eq(t, "image (enclosure)", b.ImageURL, "https://example.com/b.png")
	eq(t, "publishedAt (dc:date)", b.PublishedAt, time.Date(2026, 11, 3, 8, 0, 0, 0, time.UTC))
}

func TestParseAtom(t *testing.T) {
	items, err := parseFeed([]byte(atomSample), "https://example.com/feed.xml")
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 2 {
		t.Fatalf("got %d items, want 2", len(items))
	}
	a := items[0]
	eq(t, "title", a.Title, "Apple unveils new iPhone")
	eq(t, "url", a.URL, "https://example.com/apple")
	eq(t, "summary", a.Summary, "The new phone is faster.")
	eq(t, "image (<img> in content)", a.ImageURL, "https://example.com/hero.jpg")
	eq(t, "publishedAt", a.PublishedAt, time.Date(2026, 11, 4, 15, 0, 0, 0, time.UTC))

	b := items[1]
	eq(t, "relative url", b.URL, "https://example.com/posts/2")
	eq(t, "image (media:thumbnail)", b.ImageURL, "https://example.com/t2.jpg")
	eq(t, "publishedAt (updated)", b.PublishedAt, time.Date(2026, 11, 3, 9, 0, 0, 0, time.UTC))
}

func TestParseRDFAndErrors(t *testing.T) {
	items, err := parseFeed([]byte(rdfSample), "")
	if err != nil || len(items) != 1 || items[0].URL != "https://example.com/r1" {
		t.Fatalf("rdf: items=%+v err=%v", items, err)
	}
	if _, err := parseFeed([]byte(`<html><body>nope</body></html>`), ""); err == nil {
		t.Error("expected an error for an HTML page")
	}
}

func TestRSSFetchCapsItemsAndSendsUserAgent(t *testing.T) {
	var sb strings.Builder
	sb.WriteString(`<rss version="2.0"><channel>`)
	for i := 0; i < 60; i++ {
		fmt.Fprintf(&sb, `<item><title>Item %d</title><link>https://example.com/%d</link></item>`, i, i)
	}
	sb.WriteString(`</channel></rss>`)
	uaCh := make(chan string, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/missing" {
			http.NotFound(w, r)
			return
		}
		select {
		case uaCh <- r.UserAgent():
		default:
		}
		w.Header().Set("Content-Type", "application/rss+xml")
		fmt.Fprint(w, sb.String())
	}))
	defer srv.Close()

	p, ok := Get("rss")
	if !ok {
		t.Fatal("rss plugin not registered")
	}
	items, err := p.Fetch(context.Background(), model.DataSource{URL: srv.URL + "/feed"})
	if err != nil {
		t.Fatal(err)
	}
	eq(t, "item count", len(items), rssMaxItems)
	eq(t, "user agent", <-uaCh, "VersusBot/0.1")
	if _, err := p.Fetch(context.Background(), model.DataSource{URL: srv.URL + "/missing"}); err == nil || !strings.Contains(err.Error(), "404") {
		t.Errorf("want HTTP 404 error, got %v", err)
	}
	if err := p.Validate(model.DataSource{URL: "ftp://example.com"}); err == nil {
		t.Error("ftp URL should not validate")
	}
}

func TestESPNQuirks(t *testing.T) {
	feed := []byte(`<rss><channel><item><title>LIVE</title><description><![CDATA[null]]></description>
		<pubDate>Sun, 27 Dec 2026 20:42:57 EST</pubDate></item></channel></rss>`)
	_, here := time.Now().Zone()
	for site, zone := range map[string]int{"https://www.espn.com/espn/rss/news": here, "https://example.com/rss": -5 * 3600} {
		got, err := parseFeed(feed, site)
		want := time.Date(2026, 12, 27, 20, 42, 57, 0, time.FixedZone("", zone))
		if err != nil || len(got) != 1 || !got[0].PublishedAt.Equal(want) || got[0].Summary != "" {
			t.Errorf("%s: %+v, %v; want time %v and no summary", site, got, err, want)
		}
	}
}

func TestParseTimeFormats(t *testing.T) {
	want := time.Date(2026, 11, 5, 14, 0, 0, 0, time.UTC)
	for _, s := range []string{
		"Thu, 05 Nov 2026 14:00:00 +0000",
		"Thu, 5 Nov 2026 09:00:00 EST",
		"2026-11-05T14:00:00Z",
		"2026-11-05T16:00:00+02:00",
		"2026-11-05 14:00:00",
		"1793887200",
		"1793887200000",
	} {
		got, ok := parseTime(s)
		if !ok || !got.Equal(want) {
			t.Errorf("parseTime(%q) = %v, %v; want %v", s, got, ok, want)
		}
	}
	if got, ok := parseTime("24 Dec, 2026 +0530"); !ok || !got.Equal(time.Date(2026, 12, 23, 18, 30, 0, 0, time.UTC)) {
		t.Errorf("SEBI's date = %v, %v", got, ok)
	}
}
