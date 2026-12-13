package sources

import "versus/internal/model"

var presets = []model.SourcePreset{
	{Name: "The Verge", Kind: "rss", URL: "https://www.theverge.com/rss/index.xml", Category: "Tech", Note: "Tech, science and culture news (Atom feed)."},
	{Name: "Washington Post — Politics", Kind: "rss", URL: "https://feeds.washingtonpost.com/rss/politics", Category: "Politics", Note: "U.S. politics, Congress and the White House."},
	{Name: "Washington Post — Business", Kind: "rss", URL: "https://feeds.washingtonpost.com/rss/business", Category: "Economy", Note: "Business, markets and the economy."},
	{Name: "Washington Post — Technology", Kind: "rss", URL: "https://feeds.washingtonpost.com/rss/business/technology", Category: "Tech", Note: "Tech industry, AI and policy."},
	{Name: "Washington Post — World", Kind: "rss", URL: "https://feeds.washingtonpost.com/rss/world", Category: "World", Note: "International news."},
	{Name: "TechCrunch", Kind: "rss", URL: "https://techcrunch.com/feed/", Category: "Tech", Note: "Startups, venture capital and big tech."},
	{Name: "CoinDesk", Kind: "rss", URL: "https://www.coindesk.com/arc/outboundfeeds/rss/", Category: "Crypto", Note: "Crypto markets, regulation and DeFi."},
	{Name: "Hacker News", Kind: "rss", URL: "https://hnrss.org/frontpage", Category: "Tech", Note: "Hacker News front page via hnrss.org."},
	{Name: "BBC World", Kind: "rss", URL: "https://feeds.bbci.co.uk/news/world/rss.xml", Category: "World", Note: "Global headlines from BBC News."},
	{Name: "Ars Technica", Kind: "rss", URL: "https://feeds.arstechnica.com/arstechnica/index", Category: "Tech", Note: "In-depth technology and science."},
	{Name: "My web scraper (JSON pull)", Kind: "json", URL: "http://localhost:9000/items", Note: "Versus polls your scraper's JSON endpoint; fields are auto-detected. Edit the URL to match."},
	{Name: "My web scraper (webhook push)", Kind: "webhook", Note: "After adding, your scraper POSTs items to /api/sources/{id}/ingest. Set a secret to require X-Versus-Secret."},
}

// Presets returns the one-click source suggestions shown in the UI.
func Presets() []model.SourcePreset {
	out := make([]model.SourcePreset, len(presets))
	copy(out, presets)
	return out
}
