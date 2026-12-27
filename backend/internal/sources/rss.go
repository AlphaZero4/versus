package sources

import (
	"bytes"
	"context"
	"encoding/xml"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"versus/internal/model"
)

const rssMaxItems = 50

// rssPlugin polls RSS 2.0, Atom and RSS 1.0 (RDF) feeds.
type rssPlugin struct{ client *http.Client }

func init() { Register(&rssPlugin{client: &http.Client{Timeout: httpTimeout}}) }

func (p *rssPlugin) Kind() model.SourceKind {
	return model.SourceKind{
		Kind:        "rss",
		Label:       "RSS / Atom feed",
		Description: "Polls any RSS 2.0, Atom or RDF feed: news sites (The Verge, Washington Post, BBC …), blogs, Substack, subreddits (.rss).",
		Pull:        true,
		Fields: []model.SourceField{{
			Key:         "url",
			Label:       "Feed URL",
			Placeholder: "https://www.theverge.com/rss/index.xml",
			Help:        "Link to the RSS/Atom XML (often /feed, /rss or /index.xml).",
			Required:    true,
		}},
	}
}

func (p *rssPlugin) Validate(src model.DataSource) error { return requireHTTPURL(src.URL) }

func (p *rssPlugin) Fetch(ctx context.Context, src model.DataSource) ([]model.NewsItem, error) {
	body, err := getFeed(ctx, p.client, src.URL, map[string]string{
		"Accept": "application/rss+xml, application/atom+xml, application/rdf+xml, application/xml;q=0.9, text/xml;q=0.9, */*;q=0.5",
	})
	if err != nil {
		return nil, err
	}
	return parseFeed(body, src.URL)
}

// XML shapes shared by RSS 2.0 <item>, RDF <item> and Atom <entry>. Tags without
// a namespace match any namespace, so media:content, content:encoded and dc:date
// are matched by local name (and disambiguated by namespace where it matters).
type feedDoc struct {
	XMLName xml.Name
	Channel struct {
		Items []feedItem `xml:"item"`
	} `xml:"channel"`
	Items   []feedItem `xml:"item"`  // RDF: items are siblings of <channel>
	Entries []feedItem `xml:"entry"` // Atom
}

type feedItem struct {
	Titles       []string       `xml:"title"`
	Links        []feedLink     `xml:"link"`
	GUID         string         `xml:"guid"`
	ID           string         `xml:"id"`
	Descriptions []string       `xml:"description"`
	Summary      string         `xml:"summary"`
	Encoded      string         `xml:"encoded"` // content:encoded
	Contents     []feedContent  `xml:"content"` // Atom <content> or <media:content>
	Thumbnails   []feedMedia    `xml:"thumbnail"`
	Groups       []feedMediaGrp `xml:"group"` // media:group
	Enclosures   []feedMedia    `xml:"enclosure"`
	PubDate      string         `xml:"pubDate"`
	Published    string         `xml:"published"`
	Updated      string         `xml:"updated"`
	Dates        []string       `xml:"date"` // dc:date
	Categories   []feedCategory `xml:"category"`
}

type feedLink struct {
	Href string `xml:"href,attr"`
	Rel  string `xml:"rel,attr"`
	Type string `xml:"type,attr"`
	Text string `xml:",chardata"`
}

type feedContent struct {
	XMLName xml.Name
	URL     string `xml:"url,attr"`
	Medium  string `xml:"medium,attr"`
	Type    string `xml:"type,attr"`
	Body    string `xml:",chardata"`
}

type feedMedia struct {
	URL  string `xml:"url,attr"`
	Type string `xml:"type,attr"`
}

type feedMediaGrp struct {
	Contents   []feedContent `xml:"content"`
	Thumbnails []feedMedia   `xml:"thumbnail"`
}

type feedCategory struct {
	Term string `xml:"term,attr"`
	Text string `xml:",chardata"`
}

// ESPN writes the reader's local time but calls it EST, which can put a fresh story hours in the future.
var reESPNZone = regexp.MustCompile(` E[SD]T</pubDate>`)

// parseFeed parses an RSS/Atom/RDF document; base resolves relative links.
func parseFeed(data []byte, base string) ([]model.NewsItem, error) {
	if u, err := url.Parse(base); err == nil && strings.HasSuffix(u.Hostname(), "espn.com") {
		data = reESPNZone.ReplaceAll(data, []byte(time.Now().Format(" -0700")+"</pubDate>"))
	}
	dec := xml.NewDecoder(bytes.NewReader(data))
	dec.Strict = false          // tolerate bare "&", unquoted attributes, sloppy nesting
	dec.Entity = xml.HTMLEntity // &nbsp; &mdash; ... outside CDATA
	dec.CharsetReader = charsetReader
	var doc feedDoc
	if err := dec.Decode(&doc); err != nil {
		return nil, fmt.Errorf("parse feed: %w", err)
	}
	switch doc.XMLName.Local {
	case "rss", "RDF", "feed":
	default:
		return nil, fmt.Errorf("not an RSS/Atom feed (root element <%s>)", doc.XMLName.Local)
	}
	raw := make([]feedItem, 0, len(doc.Channel.Items)+len(doc.Items)+len(doc.Entries))
	raw = append(append(append(raw, doc.Channel.Items...), doc.Items...), doc.Entries...)
	out := make([]model.NewsItem, 0, min(len(raw), rssMaxItems))
	for i := range raw {
		if it, ok := raw[i].toNews(base); ok {
			out = append(out, it)
			if len(out) == rssMaxItems {
				break
			}
		}
	}
	return out, nil
}

func (it *feedItem) toNews(base string) (model.NewsItem, bool) {
	n := model.NewsItem{Title: firstClean(it.Titles...), URL: it.link(base)}
	if n.Title == "" && n.URL == "" {
		return n, false
	}
	bodies := it.bodies()
	n.Summary = truncate(firstClean(bodies...), summaryMax)
	n.ImageURL = it.image(base, bodies)
	for _, d := range append([]string{it.PubDate, it.Published, it.Updated}, it.Dates...) {
		if t, ok := parseTime(d); ok {
			n.PublishedAt = t
			break
		}
	}
	for _, c := range it.Categories {
		if cat := canonicalCategory(firstNonEmpty(c.Term, c.Text)); cat != "" {
			n.Category = cat
			break
		}
	}
	return n, true
}

func (it *feedItem) link(base string) string {
	for _, l := range it.Links { // RSS: <link>https://…</link>
		if u := safeURL(l.Text, base); u != "" {
			return u
		}
	}
	for _, l := range it.Links { // Atom: <link rel="alternate" href="…"/>
		if l.Href != "" && (l.Rel == "" || l.Rel == "alternate") {
			if u := safeURL(l.Href, base); u != "" {
				return u
			}
		}
	}
	for _, g := range []string{it.GUID, it.ID} { // permalink guid / URL-shaped Atom id
		if u := safeURL(g, ""); u != "" {
			return u
		}
	}
	return ""
}

// bodies returns candidate summary texts, most teaser-like first.
func (it *feedItem) bodies() []string {
	out := append([]string{}, it.Descriptions...)
	out = append(out, it.Summary)
	for _, c := range it.Contents {
		if !isMediaNS(c.XMLName.Space) {
			out = append(out, c.Body)
		}
	}
	return append(out, it.Encoded)
}

func (it *feedItem) image(base string, bodies []string) string {
	var cands []string
	addContents := func(cs []feedContent) {
		for _, c := range cs {
			if isMediaNS(c.XMLName.Space) && isImageMedia(c.URL, c.Medium, c.Type) {
				cands = append(cands, c.URL)
			}
		}
	}
	addContents(it.Contents)
	for _, g := range it.Groups {
		addContents(g.Contents)
	}
	for _, t := range it.Thumbnails {
		cands = append(cands, t.URL)
	}
	for _, g := range it.Groups {
		for _, t := range g.Thumbnails {
			cands = append(cands, t.URL)
		}
	}
	for _, e := range it.Enclosures {
		if isImageMedia(e.URL, "", e.Type) {
			cands = append(cands, e.URL)
		}
	}
	for _, l := range it.Links {
		if l.Rel == "enclosure" && isImageMedia(l.Href, "", l.Type) {
			cands = append(cands, l.Href)
		}
	}
	for _, b := range bodies { // first <img> in the HTML body
		if m := reImgSrc.FindStringSubmatch(b); m != nil {
			cands = append(cands, html.UnescapeString(m[1]))
		}
	}
	for _, c := range cands {
		if u := safeURL(c, base); u != "" {
			return u
		}
	}
	return ""
}

func isMediaNS(space string) bool {
	return space == "media" || strings.Contains(space, "search.yahoo.com/mrss")
}

func isImageMedia(u, medium, typ string) bool {
	medium, typ = strings.ToLower(medium), strings.ToLower(typ)
	switch {
	case medium == "image" || strings.HasPrefix(typ, "image/"):
		return true
	case medium != "" || typ != "":
		return false
	}
	p := strings.ToLower(u)
	if i := strings.IndexAny(p, "?#"); i >= 0 {
		p = p[:i]
	}
	for _, ext := range []string{".mp4", ".m4v", ".mov", ".webm", ".m3u8", ".mp3", ".m4a", ".ogg", ".wav", ".pdf"} {
		if strings.HasSuffix(p, ext) {
			return false
		}
	}
	return u != ""
}

// windows-1252 bytes that differ from ISO-8859-1.
var cp1252 = map[byte]rune{
	0x80: '€', 0x85: '…', 0x91: '‘', 0x92: '’', 0x93: '“', 0x94: '”',
	0x95: '•', 0x96: '–', 0x97: '—', 0x99: '™',
}

// charsetReader handles Latin-1/Windows-1252 feeds; anything else is read as UTF-8.
func charsetReader(label string, input io.Reader) (io.Reader, error) {
	switch strings.ToLower(strings.TrimSpace(label)) {
	case "iso-8859-1", "iso8859-1", "iso-8859-15", "latin1", "latin-1", "l1", "windows-1252", "cp1252":
		b, err := io.ReadAll(input)
		if err != nil {
			return nil, err
		}
		var sb strings.Builder
		sb.Grow(len(b) * 2)
		for _, c := range b {
			if r, ok := cp1252[c]; ok {
				sb.WriteRune(r)
			} else {
				sb.WriteRune(rune(c))
			}
		}
		return strings.NewReader(sb.String()), nil
	default:
		return input, nil
	}
}
