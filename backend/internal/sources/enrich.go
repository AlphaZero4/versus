package sources

import (
	"crypto/sha1"
	"encoding/hex"
	"sort"
	"strings"
	"time"
	"unicode"

	"versus/internal/model"
)

const (
	summaryMax       = 280
	titleMax         = 300
	maxRelated       = 3
	fallbackCategory = "World"
)

// Categories is the fixed category set shared with the frontend.
var Categories = []string{"Politics", "Crypto", "Economy", "Stocks", "Tech", "Sports", "World", "Culture"}

// categoryAliases maps lower-case category names/synonyms (RSS <category>,
// JSON "category", user input) to the canonical set.
var categoryAliases = map[string]string{
	"politics": "Politics", "election": "Politics", "elections": "Politics", "government": "Politics", "policy": "Politics", "us politics": "Politics",
	"crypto": "Crypto", "cryptocurrency": "Crypto", "cryptocurrencies": "Crypto", "blockchain": "Crypto", "web3": "Crypto", "defi": "Crypto", "bitcoin": "Crypto",
	"economy": "Economy", "economics": "Economy", "business": "Economy", "finance": "Economy", "money": "Economy",
	"stocks": "Stocks", "markets": "Stocks", "stock market": "Stocks", "investing": "Stocks", "equities": "Stocks",
	"tech": "Tech", "technology": "Tech", "science": "Tech", "ai": "Tech", "gadgets": "Tech", "science & technology": "Tech",
	"sports": "Sports", "sport": "Sports",
	"world": "World", "world news": "World", "international": "World", "global": "World",
	"culture": "Culture", "entertainment": "Culture", "arts": "Culture", "lifestyle": "Culture", "music": "Culture", "movies": "Culture", "film": "Culture", "tv": "Culture", "style": "Culture",
}

func canonicalCategory(s string) string {
	return categoryAliases[strings.ToLower(strings.TrimSpace(s))]
}

type keywordRule struct {
	label string
	words []string
}

// Order matters: on a score tie the earlier category wins.
var categoryRules = []keywordRule{
	{"Crypto", []string{"bitcoin", "btc", "ethereum", "ether", "crypto", "cryptocurrency", "blockchain", "solana", "stablecoin", "coinbase", "binance", "defi", "nft", "dogecoin", "xrp", "web3", "satoshi"}},
	{"Economy", []string{"inflation", "federal reserve", "fed", "interest rate", "rate cut", "rate hike", "gdp", "recession", "unemployment", "jobs report", "payrolls", "tariff", "treasury", "cpi", "economy", "economic", "economist", "central bank", "mortgage", "consumer spending", "trade deal", "deficit", "debt ceiling", "imf", "wages", "housing market"}},
	{"Stocks", []string{"stock", "stock market", "shares", "nasdaq", "s&p", "s&p 500", "dow jones", "earnings", "ipo", "wall street", "market cap", "investor", "nyse", "rally", "selloff", "dividend", "hedge fund", "valuation", "quarterly results"}},
	{"Tech", []string{"ai", "artificial intelligence", "openai", "chatgpt", "anthropic", "google", "apple", "microsoft", "nvidia", "chip", "semiconductor", "software", "startup", "iphone", "android", "smartphone", "app", "robot", "robotics", "cybersecurity", "data breach", "tech", "technology", "gadget", "laptop", "spacex", "llm", "algorithm", "cloud", "meta", "tesla", "elon musk", "silicon valley", "quantum"}},
	{"Politics", []string{"election", "president", "senate", "senator", "congress", "house speaker", "white house", "trump", "biden", "harris", "democrat", "republican", "gop", "governor", "supreme court", "campaign", "legislation", "lawmaker", "vote", "voter", "ballot", "impeachment", "midterm", "primary", "poll", "administration", "justice department", "pentagon", "cabinet", "veto", "filibuster", "mayor"}},
	{"Sports", []string{"nfl", "nba", "mlb", "nhl", "mls", "fifa", "world cup", "super bowl", "olympics", "olympic", "championship", "playoff", "soccer", "football", "basketball", "baseball", "tennis", "golf", "formula 1", "f1", "ufc", "boxing", "coach", "quarterback", "league", "tournament", "premier league", "wimbledon", "grand slam", "athlete"}},
	{"World", []string{"war", "ukraine", "russia", "china", "israel", "gaza", "iran", "united nations", "un", "nato", "european union", "eu", "india", "summit", "ceasefire", "refugee", "embassy", "foreign minister", "prime minister", "military", "missile", "troops", "border", "beijing", "moscow", "kyiv", "taiwan", "north korea", "middle east", "africa", "europe", "diplomat", "sanction"}},
	{"Culture", []string{"movie", "film", "music", "album", "song", "oscars", "oscar", "grammy", "emmy", "netflix", "tv", "celebrity", "box office", "festival", "fashion", "book", "streaming", "taylor swift", "hbo", "disney", "concert", "hollywood", "actor", "actress", "singer", "rapper", "video game", "gaming", "museum", "viral", "tiktok"}},
}

var tickerRules = []keywordRule{
	{"BTC-USD", []string{"bitcoin", "btc"}},
	{"ETH-USD", []string{"ethereum", "ether"}},
	{"SOL-USD", []string{"solana"}},
	{"DOGE-USD", []string{"dogecoin"}},
	{"XRP-USD", []string{"xrp", "ripple"}},
	{"NVDA", []string{"nvidia"}},
	{"AAPL", []string{"apple", "iphone"}},
	{"TSLA", []string{"tesla"}},
	{"MSFT", []string{"microsoft"}},
	{"GOOGL", []string{"google", "alphabet", "youtube"}},
	{"AMZN", []string{"amazon"}},
	{"META", []string{"meta", "facebook", "instagram"}},
	{"NFLX", []string{"netflix"}},
	{"AMD", []string{"amd"}},
	{"INTC", []string{"intel"}},
	{"TSM", []string{"tsmc"}},
	{"COIN", []string{"coinbase"}},
	{"TLT", []string{"fed", "federal reserve", "interest rate", "treasury", "treasuries", "bond yield"}},
	{"SPY", []string{"s&p", "s&p 500"}},
	{"QQQ", []string{"nasdaq"}},
	{"DIA", []string{"dow jones"}},
	{"USO", []string{"oil", "crude", "opec"}},
	{"GLD", []string{"gold"}},
}

var positiveWords = wordSet("surge", "surges", "surged", "soar", "soars", "soared", "rally", "rallies", "rallied",
	"gain", "gains", "gained", "jump", "jumps", "jumped", "rise", "rises", "rising", "rose", "climb", "climbs",
	"climbed", "beat", "beats", "record", "growth", "boost", "boosts", "win", "wins", "won", "victory", "approve",
	"approves", "approved", "approval", "upgrade", "upgraded", "strong", "stronger", "bullish", "profit", "profits",
	"recovery", "recover", "success", "successful", "breakthrough", "optimism", "optimistic", "deal", "agreement",
	"peace", "expand", "expands", "best", "positive", "boom", "outperform", "high", "highs")

var negativeWords = wordSet("fall", "falls", "fell", "drop", "drops", "dropped", "plunge", "plunges", "plunged",
	"crash", "crashes", "slump", "slumps", "decline", "declines", "declined", "loss", "losses", "lose", "loses",
	"lost", "miss", "misses", "missed", "weak", "weaker", "bearish", "fear", "fears", "crisis", "war", "attack",
	"attacks", "ban", "bans", "banned", "lawsuit", "sue", "sues", "sued", "fraud", "probe", "investigation",
	"recession", "layoff", "layoffs", "downgrade", "downgraded", "risk", "risks", "warning", "warns", "warned",
	"collapse", "default", "bankrupt", "bankruptcy", "death", "dead", "killed", "scandal", "worst", "concern",
	"concerns", "slowdown", "uncertainty", "protest", "protests", "strike", "hack", "hacked", "breach", "delay",
	"delayed", "fail", "fails", "failed", "failure", "selloff", "tumble", "tumbles", "tumbled", "sinks", "sank",
	"shutdown", "indicted", "conflict", "violence", "threat", "threatens", "volatile", "low", "lows")

var stopwords = wordSet("the", "and", "for", "with", "that", "this", "from", "have", "has", "are", "was", "were",
	"will", "would", "could", "should", "can", "what", "when", "where", "who", "whom", "which", "why", "how", "than",
	"then", "into", "over", "under", "before", "after", "about", "above", "below", "between", "during", "end", "its",
	"not", "but", "all", "any", "more", "most", "other", "some", "such", "only", "own", "same", "too", "very", "just",
	"also", "new", "year", "years", "month", "months", "week", "weeks", "day", "days", "time", "says", "said", "say",
	"get", "gets", "got", "make", "makes", "made", "one", "two", "three", "first", "next", "last", "least", "reach",
	"reaches", "hit", "hits", "yes", "our", "out", "off", "per", "via", "amid", "against", "his", "her", "their",
	"they", "them", "she", "him", "you", "your", "there", "here", "these", "those", "been", "being", "does", "did",
	"again", "still", "back", "now", "today", "report", "reports", "news", "price", "prices", "market", "markets",
	"percent", "win", "wins", "close")

func wordSet(words ...string) map[string]bool {
	m := make(map[string]bool, len(words))
	for _, w := range words {
		m[w] = true
	}
	return m
}

// enrichBatch normalises raw plugin/ingest items for src and drops duplicates.
// given[i] says whether item i's Sentiment was supplied (nil: non-zero = given).
func enrichBatch(src model.DataSource, raw []model.NewsItem, given []bool, markets []model.Market, now time.Time) []model.NewsItem {
	idx := indexMarkets(markets)
	out := make([]model.NewsItem, 0, len(raw))
	seen := make(map[string]bool, len(raw))
	for i, it := range raw {
		g := it.Sentiment != 0
		if i < len(given) {
			g = given[i]
		}
		e, ok := enrichItem(src, it, g, idx, now)
		if !ok || seen[e.ID] {
			continue
		}
		seen[e.ID] = true
		out = append(out, e)
	}
	return out
}

// enrichItem normalises one item; ok=false means it has no usable title.
func enrichItem(src model.DataSource, it model.NewsItem, sentimentGiven bool, markets []marketRef, now time.Time) (model.NewsItem, bool) {
	it.Title = truncate(cleanText(it.Title), titleMax)
	it.Summary = truncate(cleanText(it.Summary), summaryMax)
	it.URL = safeURL(it.URL, "")
	it.ImageURL = safeURL(it.ImageURL, "")
	if it.Title == "" {
		it.Title = truncate(it.Summary, 140)
	}
	if it.Title == "" {
		return it, false
	}
	key := it.URL
	if key == "" {
		key = strings.ToLower(it.Title)
	}
	sum := sha1.Sum([]byte(key))
	it.ID = src.ID + "-" + hex.EncodeToString(sum[:])[:12]
	it.SourceID = src.ID
	if it.Source = cleanText(it.Source); it.Source == "" {
		it.Source = src.Name
	}

	titleN, summaryN := normalizeText(it.Title), normalizeText(it.Summary)
	all := titleN + summaryN
	switch {
	case canonicalCategory(it.Category) != "":
		it.Category = canonicalCategory(it.Category)
	case canonicalCategory(src.Category) != "":
		it.Category = canonicalCategory(src.Category)
	default:
		it.Category = inferCategory(titleN, summaryN)
	}
	it.Tickers = mergeTickers(it.Tickers, detectTickers(all))
	if sentimentGiven {
		it.Sentiment = round2(clamp(it.Sentiment, -1, 1))
	} else {
		it.Sentiment = lexiconSentiment(all)
	}
	it.RelatedMarketIDs = relatedMarkets(markets, it.Tickers, significantTokens(all), it.RelatedMarketIDs)
	if it.PublishedAt.IsZero() || it.PublishedAt.After(now.Add(10*time.Minute)) {
		it.PublishedAt = now
	}
	it.PublishedAt = it.PublishedAt.UTC()
	return it, true
}

// normalizeText lower-cases s, keeps letters/digits/'&' and pads every word
// with single spaces (" s&p 500 rally "), so phrases match on word boundaries.
func normalizeText(s string) string {
	var b strings.Builder
	b.Grow(len(s) + 2)
	b.WriteByte(' ')
	space := true
	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '&' {
			b.WriteRune(r)
			space = false
		} else if !space {
			b.WriteByte(' ')
			space = true
		}
	}
	if !space {
		b.WriteByte(' ')
	}
	return b.String()
}

// hasPhrase matches a lower-case phrase (or its plural) on word boundaries.
func hasPhrase(norm, phrase string) bool {
	return strings.Contains(norm, " "+phrase+" ") || strings.Contains(norm, " "+phrase+"s ")
}

func inferCategory(titleN, summaryN string) string {
	best, bestScore := fallbackCategory, 0
	for _, r := range categoryRules {
		score := 0
		for _, w := range r.words {
			if hasPhrase(titleN, w) {
				score += 2
			}
			if hasPhrase(summaryN, w) {
				score++
			}
		}
		if score > bestScore {
			best, bestScore = r.label, score
		}
	}
	return best
}

func detectTickers(norm string) []string {
	var out []string
	for _, r := range tickerRules {
		for _, w := range r.words {
			if hasPhrase(norm, w) {
				out = append(out, r.label)
				break
			}
		}
	}
	return out
}

func mergeTickers(given, detected []string) []string {
	out := make([]string, 0, len(given)+len(detected))
	seen := map[string]bool{}
	for _, list := range [][]string{given, detected} {
		for _, t := range list {
			t = strings.ToUpper(strings.TrimSpace(t))
			if t != "" && !seen[t] {
				seen[t] = true
				out = append(out, t)
			}
		}
	}
	return out
}

// lexiconSentiment is a tiny bag-of-words score in [-1, 1].
func lexiconSentiment(norm string) float64 {
	pos, neg := 0, 0
	for _, w := range strings.Fields(norm) {
		if positiveWords[w] {
			pos++
		} else if negativeWords[w] {
			neg++
		}
	}
	if pos+neg == 0 {
		return 0
	}
	return round2(clamp(float64(pos-neg)/float64(pos+neg+2), -1, 1))
}

// significantTokens returns stemmed content words (≥3 chars, no stopwords/numbers).
func significantTokens(norm string) map[string]bool {
	out := map[string]bool{}
	for _, tok := range strings.Fields(norm) {
		if len(tok) < 3 || stopwords[tok] || strings.Trim(tok, "0123456789") == "" {
			continue
		}
		if len(tok) > 4 && strings.HasSuffix(tok, "s") && !strings.HasSuffix(tok, "ss") {
			tok = tok[:len(tok)-1]
		}
		out[tok] = true
	}
	return out
}

type marketRef struct {
	id      string
	tickers map[string]bool
	tokens  map[string]bool
}

func indexMarkets(ms []model.Market) []marketRef {
	out := make([]marketRef, 0, len(ms))
	for _, m := range ms {
		if m.ID == "" {
			continue
		}
		r := marketRef{id: m.ID, tickers: map[string]bool{}, tokens: significantTokens(normalizeText(m.Question + " " + strings.Join(m.Tags, " ")))}
		for _, t := range m.Tickers {
			r.tickers[strings.ToUpper(strings.TrimSpace(t))] = true
		}
		out = append(out, r)
	}
	return out
}

// relatedMarkets keeps given IDs and adds up to maxRelated markets that share a
// ticker or at least two significant tokens, best match first.
func relatedMarkets(idx []marketRef, tickers []string, tokens map[string]bool, given []string) []string {
	out := make([]string, 0, maxRelated)
	seen := map[string]bool{}
	for _, id := range given {
		if id = strings.TrimSpace(id); id != "" && !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	type cand struct {
		id    string
		score int
	}
	var cands []cand
	for _, m := range idx {
		if seen[m.id] {
			continue
		}
		tk, tw := 0, 0
		for _, t := range tickers {
			if m.tickers[t] {
				tk++
			}
		}
		for tok := range tokens {
			if m.tokens[tok] {
				tw++
			}
		}
		if tk == 0 && tw < 2 {
			continue
		}
		cands = append(cands, cand{m.id, tk*3 + tw})
	}
	sort.Slice(cands, func(i, j int) bool {
		if cands[i].score != cands[j].score {
			return cands[i].score > cands[j].score
		}
		return cands[i].id < cands[j].id
	})
	for _, c := range cands {
		if len(out) >= maxRelated {
			break
		}
		out = append(out, c.id)
	}
	return out
}
