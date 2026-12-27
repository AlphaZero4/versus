package sources

import "versus/internal/model"

// Groups a fresh install does not start with: they are noisy, or need setting up.
const (
	groupSpecialist = "Specialist"
	groupOwn        = "Your own scraper"
)

type feed struct{ name, url, category, note string } // category "" = detect it per item

// feeds are free feeds that need no key, by the group shown in the UI. Each one
// answered with current items on 27 Dec 2026. Google News RSS is left out on
// purpose: its terms do not allow use in other apps.
var feeds = []struct {
	group string
	feeds []feed
}{
	{"World news", []feed{
		{"BBC World", "https://feeds.bbci.co.uk/news/world/rss.xml", "World", ""},
		{"Guardian World", "https://www.theguardian.com/world/rss", "World", ""},
		{"Al Jazeera", "https://www.aljazeera.com/xml/rss/all.xml", "", ""},
		{"DW", "https://rss.dw.com/rdf/rss-en-all", "", "Germany's international broadcaster."},
		{"France 24", "https://www.france24.com/en/rss", "", ""},
		{"New York Times", "https://rss.nytimes.com/services/xml/rss/nyt/HomePage.xml", "", "Front page headlines."},
		{"Washington Post World", "https://feeds.washingtonpost.com/rss/world", "World", ""},
		{"NPR News", "https://feeds.npr.org/1001/rss.xml", "", ""},
		{"CBS News", "https://www.cbsnews.com/latest/rss/main", "", ""},
		{"ABC News", "https://abcnews.go.com/abcnews/topstories", "", ""},
		{"NBC News", "https://feeds.nbcnews.com/nbcnews/public/news", "", ""},
		{"Fox News", "https://moxie.foxnews.com/google-publisher/latest.xml", "", ""},
		{"South China Morning Post", "https://www.scmp.com/rss/91/feed", "", ""},
		{"Nikkei Asia", "https://asia.nikkei.com/rss/feed/nar", "", ""},
		{"Global Voices", "https://globalvoices.org/feed/", "World", "Local reporting from 160+ countries."},
	}},
	{"US politics", []feed{
		{"Politico", "https://rss.politico.com/politics-news.xml", "Politics", ""},
		{"The Hill", "https://thehill.com/feed/", "Politics", ""},
		{"Axios", "https://api.axios.com/feed/", "", ""},
		{"NPR Politics", "https://feeds.npr.org/1014/rss.xml", "Politics", ""},
		{"Guardian US politics", "https://www.theguardian.com/us-news/us-politics/rss", "Politics", ""},
		{"Washington Post Politics", "https://feeds.washingtonpost.com/rss/politics", "Politics", ""},
		{"ProPublica", "https://www.propublica.org/feeds/propublica/main", "Politics", "Investigations."},
		{"White House", "https://www.whitehouse.gov/news/feed/", "Politics", "Official announcements."},
	}},
	{"Business and markets", []feed{
		{"CNBC Top News", "https://search.cnbc.com/rs/search/combinedcms/view.xml?partnerId=wrss01&id=100003114", "", ""},
		{"CNBC Finance", "https://search.cnbc.com/rs/search/combinedcms/view.xml?partnerId=wrss01&id=10000664", "Stocks", ""},
		{"CNBC Economy", "https://search.cnbc.com/rs/search/combinedcms/view.xml?partnerId=wrss01&id=20910258", "Economy", ""},
		{"MarketWatch", "https://feeds.content.dowjones.io/public/rss/mw_topstories", "Stocks", ""},
		{"Seeking Alpha", "https://seekingalpha.com/market_currents.xml", "Stocks", "Short market updates."},
		{"Investing.com", "https://www.investing.com/rss/news.rss", "Stocks", ""},
		{"Financial Times", "https://www.ft.com/rss/home", "Economy", "Headlines; articles need a subscription."},
		{"New York Times Business", "https://rss.nytimes.com/services/xml/rss/nyt/Business.xml", "Economy", ""},
		{"BBC Business", "https://feeds.bbci.co.uk/news/business/rss.xml", "Economy", ""},
		{"Guardian Business", "https://www.theguardian.com/business/rss", "Economy", ""},
		{"Washington Post Business", "https://feeds.washingtonpost.com/rss/business", "Economy", ""},
		{"NPR Economy", "https://feeds.npr.org/1017/rss.xml", "Economy", ""},
	}},
	{"Central banks and regulators", []feed{
		{"Federal Reserve", "https://www.federalreserve.gov/feeds/press_all.xml", "Economy", "Rate decisions and press releases."},
		{"European Central Bank", "https://www.ecb.europa.eu/rss/press.html", "Economy", ""},
		{"Bank of England", "https://www.bankofengland.co.uk/rss/news", "Economy", ""},
		{"Reserve Bank of India", "https://www.rbi.org.in/pressreleases_rss.xml", "Economy", ""},
		{"US jobs and inflation (BLS)", "https://www.bls.gov/feed/bls_latest.rss", "Economy", "CPI, payrolls and unemployment."},
		{"US GDP and spending (BEA)", "https://apps.bea.gov/rss/rss.xml", "Economy", ""},
		{"US energy (EIA)", "https://www.eia.gov/rss/todayinenergy.xml", "Economy", "Oil, gas and power."},
		{"SEC", "https://www.sec.gov/news/pressreleases.rss", "Stocks", "US markets regulator."},
		{"SEBI", "https://www.sebi.gov.in/sebirss.xml", "Stocks", "India's markets regulator."},
		{"CFTC", "https://www.cftc.gov/RSS/RSSGP/rssgp.xml", "Stocks", "US futures and crypto derivatives."},
		{"FTC", "https://www.ftc.gov/feeds/press-release.xml", "Economy", "US competition cases."},
		{"US Justice Department", "https://www.justice.gov/news/rss?m=1", "Politics", ""},
		{"FDA", "https://www.fda.gov/about-fda/contact-fda/stay-informed/rss-feeds/press-releases/rss.xml", "Stocks", "US drug approvals."},
	}},
	{"Crypto", []feed{
		{"CoinDesk", "https://www.coindesk.com/arc/outboundfeeds/rss/", "Crypto", ""},
		{"Cointelegraph", "https://cointelegraph.com/rss", "Crypto", ""},
		{"Decrypt", "https://decrypt.co/feed", "Crypto", ""},
		{"The Block", "https://www.theblock.co/rss.xml", "Crypto", ""},
		{"Bitcoin Magazine", "https://bitcoinmagazine.com/feed", "Crypto", ""},
	}},
	{"Technology", []feed{
		{"The Verge", "https://www.theverge.com/rss/index.xml", "Tech", ""},
		{"TechCrunch", "https://techcrunch.com/feed/", "Tech", ""},
		{"Ars Technica", "https://feeds.arstechnica.com/arstechnica/index", "Tech", ""},
		{"Wired", "https://www.wired.com/feed/rss", "Tech", ""},
		{"Engadget", "https://www.engadget.com/rss.xml", "Tech", ""},
		{"MIT Technology Review", "https://www.technologyreview.com/feed/", "Tech", ""},
		{"The Register", "https://www.theregister.com/headlines.atom", "Tech", ""},
		{"Hacker News", "https://news.ycombinator.com/rss", "Tech", "What programmers are reading."},
		{"BBC Technology", "https://feeds.bbci.co.uk/news/technology/rss.xml", "Tech", ""},
		{"Guardian Technology", "https://www.theguardian.com/technology/rss", "Tech", ""},
		{"Washington Post Technology", "https://feeds.washingtonpost.com/rss/business/technology", "Tech", ""},
	}},
	{"Science and climate", []feed{
		{"NASA", "https://www.nasa.gov/news-release/feed/", "Tech", ""},
		{"BBC Science", "https://feeds.bbci.co.uk/news/science_and_environment/rss.xml", "Tech", ""},
		{"ScienceDaily", "https://www.sciencedaily.com/rss/all.xml", "Tech", ""},
		{"Phys.org", "https://phys.org/rss-feed/", "Tech", ""},
		{"Carbon Brief", "https://www.carbonbrief.org/feed/", "World", "Climate and energy policy."},
		{"The Conversation", "https://theconversation.com/us/articles.atom", "", "Articles by academics."},
	}},
	{"Sport", []feed{
		{"BBC Sport", "https://feeds.bbci.co.uk/sport/rss.xml", "Sports", ""},
		{"ESPN", "https://www.espn.com/espn/rss/news", "Sports", ""},
		{"Sky Sports", "https://www.skysports.com/rss/12040", "Sports", ""},
		{"ESPNcricinfo", "https://www.espncricinfo.com/rss/content/story/feeds/0.xml", "Sports", ""},
		{"Guardian Football", "https://www.theguardian.com/football/rss", "Sports", ""},
	}},
	{"Film and TV", []feed{
		{"Variety", "https://variety.com/feed/", "Culture", ""},
		{"The Hollywood Reporter", "https://www.hollywoodreporter.com/feed/", "Culture", ""},
		{"Deadline", "https://deadline.com/feed/", "Culture", ""},
	}},
	{"India", []feed{
		{"The Hindu", "https://www.thehindu.com/news/national/feeder/default.rss", "", ""},
		{"The Hindu Business", "https://www.thehindu.com/business/feeder/default.rss", "Economy", ""},
		{"Indian Express", "https://indianexpress.com/feed/", "", ""},
		{"NDTV", "https://feeds.feedburner.com/ndtvnews-top-stories", "", ""},
		{"Times of India", "https://timesofindia.indiatimes.com/rssfeedstopstories.cms", "", ""},
		{"Economic Times", "https://economictimes.indiatimes.com/rssfeedstopstories.cms", "Economy", ""},
		{"Economic Times Markets", "https://economictimes.indiatimes.com/markets/rssfeeds/1977021501.cms", "Stocks", ""},
		{"Mint Markets", "https://www.livemint.com/rss/markets", "Stocks", ""},
	}},
}

// presets are the one-click sources shown in the UI.
var presets = func() []model.SourcePreset {
	var out []model.SourcePreset
	for _, g := range feeds {
		for _, f := range g.feeds {
			out = append(out, model.SourcePreset{Group: g.group, Name: f.name, Kind: "rss", URL: f.url, Category: f.category, Note: f.note})
		}
	}
	return append(out,
		model.SourcePreset{Group: "Science and climate", Name: "Spaceflight News", Kind: "json", Category: "Tech",
			URL: "https://api.spaceflightnewsapi.net/v4/articles/?limit=50", Options: map[string]string{"sourceField": "news_site"}},
		model.SourcePreset{Group: "Science and climate", Name: "Major earthquakes (USGS)", Kind: "json", Category: "World",
			URL:     "https://earthquake.usgs.gov/earthquakes/feed/v1.0/summary/significant_week.geojson",
			Options: map[string]string{"itemsPath": "features", "titleField": "properties.title", "urlField": "properties.url", "dateField": "properties.time"}},
		model.SourcePreset{Group: groupSpecialist, Name: "World press: rates and inflation (GDELT)", Kind: "gdelt",
			Options: map[string]string{"query": `("interest rates" OR inflation OR "central bank") sourcelang:english`},
			Note:    "Searches news sites worldwide. Wide but mixed quality. Change the search words after adding it."},
		model.SourcePreset{Group: groupSpecialist, Name: "SEC company filings (8-K)", Kind: "rss", Category: "Stocks",
			URL:  "https://www.sec.gov/cgi-bin/browse-edgar?action=getcurrent&type=8-K&company=&dateb=&owner=include&count=40&output=atom",
			Note: "Every US company announcement as it is filed, often hundreds a day."},
		model.SourcePreset{Group: groupSpecialist, Name: "US rules and orders (Federal Register)", Kind: "json", Category: "Politics",
			URL:     "https://www.federalregister.gov/api/v1/documents.json?per_page=50&order=newest&conditions[type][]=RULE&conditions[type][]=PRESDOCU",
			Options: map[string]string{"urlField": "html_url", "summaryField": "abstract", "dateField": "publication_date", "sourceField": "agencies"},
			Note:    "New federal rules and presidential documents, about 15 a day."},
		model.SourcePreset{Group: groupOwn, Name: "My web scraper (JSON pull)", Kind: "json", URL: "http://localhost:9000/items",
			Note: "Versus polls your scraper's JSON endpoint; fields are auto-detected. Edit the URL to match."},
		model.SourcePreset{Group: groupOwn, Name: "My web scraper (webhook push)", Kind: "webhook",
			Note: "After adding, your scraper POSTs items to /api/sources/{id}/ingest. Set a secret to require X-Versus-Secret."},
	)
}()

// Presets returns the one-click source suggestions shown in the UI.
func Presets() []model.SourcePreset {
	out := make([]model.SourcePreset, len(presets))
	copy(out, presets)
	return out
}
