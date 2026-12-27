package seed

import (
	"math"
	"math/rand"
	"time"

	"versus/internal/model"
)

// marketSpec is the authoring form of a demo market. Binary markets set yes
// (the YES probability); multi markets set labels and probs, one probability
// per label. Outcome votes, daily volume and timestamps are derived.
type marketSpec struct {
	id, category, icon    string
	question, description string
	tags, tickers         []string
	yes                   float64
	labels                []string
	probs                 []float64
	votes                 int
	end                   time.Time // calendar end date, relative to authoredOn
	ageDays               int       // CreatedAt is about now-ageDays
	trending              bool
}

// Markets returns the 30 demo markets: 8 categories, 21 binary and 9 multi.
func Markets(now time.Time) []model.Market {
	rng := rand.New(rand.NewSource(seedValue))
	out := make([]model.Market, 0, len(marketSpecs))
	for _, s := range marketSpecs {
		out = append(out, s.build(now, rng))
	}
	return out
}

// Questions returns the same questions with nothing made up: their real calendar
// end dates, even odds and no votes.
func Questions() []model.Market {
	out := Markets(authoredOn)
	for i := range out {
		m := &out[i]
		m.CreatedAt, m.TotalVotes, m.Volume24h, m.Trending = authoredOn, 0, 0, false
		for j := range m.Outcomes {
			m.Outcomes[j].Votes, m.Outcomes[j].Probability = 0, 1/float64(len(m.Outcomes))
		}
	}
	return out
}

func (s marketSpec) build(now time.Time, rng *rand.Rand) model.Market {
	jitter := time.Duration(rng.Intn(12*60)) * time.Minute
	m := model.Market{
		ID:          s.id,
		Question:    s.question,
		Description: s.description,
		Category:    s.category,
		Tags:        clone(s.tags),
		Icon:        s.icon,
		TotalVotes:  s.votes,
		EndDate:     now.Add(s.end.Sub(authoredOn)),
		CreatedAt:   now.Add(-time.Duration(s.ageDays)*day - jitter),
		Status:      "open",
		Tickers:     clone(s.tickers),
		Trending:    s.trending,
	}
	if len(s.labels) == 0 {
		m.Type = "binary"
		m.Outcomes = []model.Outcome{
			{ID: "yes", Label: "Yes", Probability: s.yes},
			{ID: "no", Label: "No", Probability: 1 - s.yes},
		}
	} else {
		m.Type = "multi"
		m.Outcomes = make([]model.Outcome, len(s.labels))
		for i, label := range s.labels {
			m.Outcomes[i] = model.Outcome{ID: slug(label), Label: label, Probability: s.probs[i]}
		}
	}
	normalize(m.Outcomes)
	allocateVotes(m.Outcomes, s.votes)

	// Daily volume is 2–15% of all votes; trending markets sit at the busy end.
	lo, hi := 0.021, 0.10
	if s.trending {
		lo, hi = 0.08, 0.149
	}
	m.Volume24h = int(math.Round(float64(s.votes) * (lo + (hi-lo)*rng.Float64())))
	return m
}

// normalize rescales probabilities to sum to 1 at 4 decimal places, giving
// the rounding remainder to the most likely outcome.
func normalize(outs []model.Outcome) {
	sum, top := 0.0, 0
	for i, o := range outs {
		sum += o.Probability
		if o.Probability > outs[top].Probability {
			top = i
		}
	}
	rest := 0.0
	for i := range outs {
		if i != top {
			outs[i].Probability = round(outs[i].Probability/sum, 4)
			rest += outs[i].Probability
		}
	}
	outs[top].Probability = round(1-rest, 4)
}

// allocateVotes splits total across outcomes in proportion to probability,
// giving the rounding remainder to the outcome with the most votes.
func allocateVotes(outs []model.Outcome, total int) {
	assigned, top := 0, 0
	for i := range outs {
		outs[i].Votes = int(math.Round(outs[i].Probability * float64(total)))
		assigned += outs[i].Votes
		if outs[i].Votes > outs[top].Votes {
			top = i
		}
	}
	outs[top].Votes += total - assigned
}

var marketSpecs = []marketSpec{
	// ---------- Politics ----------
	{id: "shutdown-before-feb-2027", category: "Politics", icon: "🏛️", trending: true,
		question:    "Will the U.S. government shut down before Feb 1, 2027?",
		description: "Resolves YES if a lapse in appropriations triggers a federal government shutdown that begins before 12:00 AM ET on Feb 1, 2027. Confirmation requires an OMB lapse notice or agency furlough announcements; otherwise this market resolves NO.",
		tags:        []string{"shutdown", "congress", "budget", "appropriations"}, tickers: []string{"SPY", "TLT"},
		yes: 0.31, votes: 48210, end: on(2027, 2, 1), ageDays: 41},
	{id: "federal-ai-law-2027", category: "Politics", icon: "⚖️",
		question:    "Will Congress pass a federal AI preemption law by Sep 30, 2027?",
		description: "Resolves YES if a bill that expressly preempts state AI regulation is signed into law by Sep 30, 2027. Executive orders, agency guidance and appropriations riders do not count.",
		tags:        []string{"ai", "regulation", "congress", "preemption"}, tickers: []string{"NVDA", "MSFT", "GOOGL"},
		yes: 0.22, votes: 12850, end: on(2027, 9, 30), ageDays: 63},
	{id: "gallup-top-issue-mar-2027", category: "Politics", icon: "🗳️",
		question:    "Top issue in Gallup's March 2027 'most important problem' poll?",
		description: "Resolves to the category with the highest share of mentions in Gallup's 'most important problem' question for its March 2027 survey. Categories follow Gallup's published coding; a tie resolves to the category Gallup lists first.",
		tags:        []string{"gallup", "polling", "voters", "economy"}, tickers: []string{},
		labels: []string{"Government / leadership", "The economy", "Immigration", "Inflation / cost of living", "Healthcare"},
		probs:  []float64{0.38, 0.24, 0.16, 0.14, 0.08}, votes: 6420, end: on(2027, 4, 5), ageDays: 22},
	{id: "min-wage-hike-2027", category: "Politics", icon: "💵",
		question:    "Will the federal minimum wage rise above $7.25 by Sep 30, 2027?",
		description: "Resolves YES if legislation raising the federal minimum wage above $7.25 per hour is signed into law by Sep 30, 2027, regardless of when the increase takes effect. State and local increases do not count.",
		tags:        []string{"minimum wage", "labor", "congress", "wages"}, tickers: []string{},
		yes: 0.07, votes: 3940, end: on(2027, 9, 30), ageDays: 77},

	// ---------- Crypto ----------
	{id: "btc-150k-dec-2026", category: "Crypto", icon: "💰", trending: true,
		question:    "Bitcoin above $150K on Dec 31, 2026?",
		description: "Resolves YES if the Coinbase BTC-USD 1-minute candle closing at 11:59 PM ET on Dec 31, 2026 closes above $150,000. Otherwise resolves NO.",
		tags:        []string{"bitcoin", "btc", "crypto", "etf"}, tickers: []string{"BTC-USD", "COIN", "MSTR"},
		yes: 0.27, votes: 214600, end: on(2027, 1, 1), ageDays: 88},
	{id: "eth-5k-mar-2027", category: "Crypto", icon: "💎",
		question:    "Ethereum above $5,000 on Mar 31, 2027?",
		description: "Resolves YES if the Coinbase ETH-USD 1-minute candle closing at 11:59 PM ET on Mar 31, 2027 closes above $5,000. Otherwise resolves NO.",
		tags:        []string{"ethereum", "eth", "crypto", "staking"}, tickers: []string{"ETH-USD", "COIN"},
		yes: 0.34, votes: 96300, end: on(2027, 4, 1), ageDays: 54},
	{id: "btc-range-mar-2027", category: "Crypto", icon: "🪙",
		question:    "Bitcoin price range on Mar 31, 2027?",
		description: "Resolves to the bucket containing the Coinbase BTC-USD price at 11:59 PM ET on Mar 31, 2027. A price exactly on a boundary resolves to the higher bucket.",
		tags:        []string{"bitcoin", "btc", "crypto", "price"}, tickers: []string{"BTC-USD", "MSTR", "COIN"},
		labels: []string{"Below $80K", "$80K–$120K", "$120K–$160K", "$160K–$200K", "Above $200K"},
		probs:  []float64{0.12, 0.33, 0.31, 0.16, 0.08}, votes: 58900, end: on(2027, 4, 1), ageDays: 31},
	{id: "stablecoin-400b-2027", category: "Crypto", icon: "💱",
		question:    "Will total stablecoin supply top $400B by Jun 30, 2027?",
		description: "Resolves YES if total stablecoin market capitalization, as reported by DefiLlama, exceeds $400 billion on any day before 11:59 PM ET on Jun 30, 2027. Otherwise resolves NO.",
		tags:        []string{"stablecoins", "usdt", "usdc", "crypto", "payments"}, tickers: []string{"COIN", "ETH-USD"},
		yes: 0.58, votes: 21700, end: on(2027, 7, 1), ageDays: 45},

	// ---------- Economy ----------
	{id: "fed-cut-dec-2026", category: "Economy", icon: "🏦", trending: true,
		question:    "Will the Fed cut rates at its December 2026 meeting?",
		description: "Resolves YES if the FOMC lowers the upper bound of the federal funds target range at its meeting concluding Dec 9, 2026. A hold or a hike resolves NO, based on the official FOMC statement.",
		tags:        []string{"fed", "fomc", "rate cut", "interest rates"}, tickers: []string{"TLT", "SPY", "DXY", "GLD"},
		yes: 0.64, votes: 187400, end: on(2026, 12, 9), ageDays: 70},
	{id: "fed-cuts-h1-2027", category: "Economy", icon: "✂️",
		question:    "How many Fed rate cuts in the first half of 2027?",
		description: "Counts 25 bp cuts to the federal funds target range announced between Jan 1 and Jun 30, 2027, including inter-meeting moves; a 50 bp cut counts as two. Hikes do not offset cuts.",
		tags:        []string{"fed", "fomc", "rate cut", "2027"}, tickers: []string{"TLT", "SPY", "DXY"},
		labels: []string{"None", "One", "Two", "Three or more"},
		probs:  []float64{0.18, 0.34, 0.31, 0.17}, votes: 64800, end: on(2027, 7, 1), ageDays: 38},
	{id: "cpi-below-2-5-feb-2027", category: "Economy", icon: "🛒",
		question:    "Will U.S. CPI inflation for Feb 2027 come in below 2.5%?",
		description: "Resolves YES if the year-over-year change in headline CPI-U for February 2027, as first published by the BLS in March 2027, is below 2.5%. Later revisions are ignored.",
		tags:        []string{"cpi", "inflation", "bls", "prices"}, tickers: []string{"TLT", "SPY", "GLD"},
		yes: 0.29, votes: 18350, end: on(2027, 3, 11), ageDays: 29},
	{id: "unemployment-5pct-2027", category: "Economy", icon: "👷",
		question:    "Will U.S. unemployment hit 5.0% by Jun 30, 2027?",
		description: "Resolves YES if any BLS Employment Situation report released by Jun 30, 2027 shows a headline (U-3) unemployment rate of 5.0% or higher. Otherwise resolves NO.",
		tags:        []string{"unemployment", "jobs", "labor", "recession"}, tickers: []string{"SPY", "TLT", "QQQ"},
		yes: 0.21, votes: 15900, end: on(2027, 7, 1), ageDays: 57},

	// ---------- Stocks ----------
	{id: "largest-company-jun-2027", category: "Stocks", icon: "👑", trending: true,
		question:    "World's largest company by market cap on Jun 30, 2027?",
		description: "Resolves to the company with the highest market capitalization at the U.S. market close on Jun 30, 2027, per Bloomberg or Yahoo Finance. If a company not listed here leads, resolves to Other.",
		tags:        []string{"market cap", "nvidia", "microsoft", "apple", "megacap"}, tickers: []string{"NVDA", "MSFT", "AAPL", "GOOGL", "AMZN"},
		labels: []string{"NVIDIA", "Microsoft", "Apple", "Alphabet", "Amazon", "Other"},
		probs:  []float64{0.52, 0.17, 0.15, 0.11, 0.03, 0.02}, votes: 132700, end: on(2027, 7, 1), ageDays: 84},
	{id: "spx-record-dec-2026", category: "Stocks", icon: "📈",
		question:    "Will the S&P 500 set a record close in December 2026?",
		description: "Resolves YES if the S&P 500 index closes above its prior all-time closing high on any trading day in December 2026. Uses official S&P Dow Jones Indices closing values.",
		tags:        []string{"s&p 500", "stocks", "record", "rally"}, tickers: []string{"SPY", "QQQ", "VIX"},
		yes: 0.55, votes: 41200, end: on(2027, 1, 1), ageDays: 33},
	{id: "vix-30-q1-2027", category: "Stocks", icon: "🌪️",
		question:    "Will the VIX close above 30 before Apr 1, 2027?",
		description: "Resolves YES if the Cboe Volatility Index (VIX) closes above 30 on any trading day before Apr 1, 2027. Intraday highs do not count.",
		tags:        []string{"vix", "volatility", "stocks", "options"}, tickers: []string{"VIX", "SPY", "QQQ"},
		yes: 0.24, votes: 9800, end: on(2027, 4, 1), ageDays: 19},
	{id: "apple-split-2027", category: "Stocks", icon: "🍎",
		question:    "Will Apple announce a stock split before Jul 1, 2027?",
		description: "Resolves YES if Apple officially announces a forward stock split of its common shares before Jul 1, 2027; the split need not take effect by then. Reverse splits do not count.",
		tags:        []string{"apple", "aapl", "stock split"}, tickers: []string{"AAPL"},
		yes: 0.12, votes: 7450, end: on(2027, 7, 1), ageDays: 66},

	// ---------- Tech ----------
	{id: "top-ai-lab-mar-2027", category: "Tech", icon: "🧠", trending: true,
		question:    "Which company will have the top AI model on Mar 31, 2027?",
		description: "Resolves to the company whose model ranks #1 on the LMArena text leaderboard at 12:00 PM ET on Mar 31, 2027. Ties resolve to the company whose model was released first.",
		tags:        []string{"ai", "llm", "leaderboard", "openai", "google"}, tickers: []string{"GOOGL", "MSFT", "AMZN", "NVDA"},
		labels: []string{"Google", "OpenAI", "Anthropic", "xAI", "Other"},
		probs:  []float64{0.36, 0.29, 0.18, 0.11, 0.06}, votes: 88400, end: on(2027, 3, 31), ageDays: 47},
	{id: "starship-prop-transfer-2027", category: "Tech", icon: "🚀", trending: true,
		question:    "Will Starship complete a ship-to-ship propellant transfer by Jun 30, 2027?",
		description: "Resolves YES if SpaceX or NASA confirms that two Starship vehicles transferred cryogenic propellant in orbit by Jun 30, 2027. Transfers between tanks on a single vehicle do not count.",
		tags:        []string{"starship", "spacex", "nasa", "space"}, tickers: []string{},
		yes: 0.41, votes: 36700, end: on(2027, 7, 1), ageDays: 52},
	{id: "nvda-beat-feb-2027", category: "Tech", icon: "🖥️",
		question:    "Will NVIDIA beat its own revenue guidance in Feb 2027 earnings?",
		description: "Resolves YES if NVIDIA's reported Q4 fiscal 2027 revenue exceeds the midpoint of the outlook it gave in its prior quarterly report. Resolves on the earnings release expected in late February 2027.",
		tags:        []string{"nvidia", "earnings", "ai", "chips"}, tickers: []string{"NVDA", "QQQ"},
		yes: 0.81, votes: 52300, end: on(2027, 2, 26), ageDays: 26},
	{id: "waymo-nyc-2027", category: "Tech", icon: "🚕",
		question:    "Will Waymo launch paid robotaxi rides in New York City by Jun 30, 2027?",
		description: "Resolves YES if Waymo offers paid, fully driverless rides to the public in any part of New York City by Jun 30, 2027. Testing programs and rides with a safety driver do not count.",
		tags:        []string{"waymo", "robotaxi", "self-driving", "new york"}, tickers: []string{"GOOGL", "UBER", "TSLA"},
		yes: 0.19, votes: 11200, end: on(2027, 7, 1), ageDays: 71},

	// ---------- Sports ----------
	{id: "superbowl-lxi-winner", category: "Sports", icon: "🏈", trending: true,
		question:    "Super Bowl LXI winner?",
		description: "Resolves to the team that wins Super Bowl LXI, scheduled for Feb 14, 2027 at SoFi Stadium in Inglewood, California. Any team not listed resolves to 'Any other team'.",
		tags:        []string{"nfl", "super bowl", "football"}, tickers: []string{},
		labels: []string{"Kansas City Chiefs", "Philadelphia Eagles", "Buffalo Bills", "Baltimore Ravens", "Detroit Lions", "Any other team"},
		probs:  []float64{0.16, 0.15, 0.14, 0.12, 0.11, 0.32}, votes: 176900, end: on(2027, 2, 15), ageDays: 85},
	{id: "nba-champion-2027", category: "Sports", icon: "🏀",
		question:    "2027 NBA champion?",
		description: "Resolves to the team that wins the 2027 NBA Finals, expected to conclude in June 2027. Any team not listed resolves to 'Any other team'.",
		tags:        []string{"nba", "basketball", "finals"}, tickers: []string{},
		labels: []string{"Oklahoma City Thunder", "Denver Nuggets", "New York Knicks", "Cleveland Cavaliers", "Boston Celtics", "Any other team"},
		probs:  []float64{0.27, 0.14, 0.13, 0.12, 0.08, 0.26}, votes: 73500, end: on(2027, 6, 25), ageDays: 60},
	{id: "arsenal-epl-2027", category: "Sports", icon: "⚽",
		question:    "Will Arsenal win the 2026–27 Premier League?",
		description: "Resolves YES if Arsenal are confirmed 2026–27 Premier League champions; the season is scheduled to end in May 2027. Any other champion resolves NO.",
		tags:        []string{"premier league", "arsenal", "soccer"}, tickers: []string{},
		yes: 0.38, votes: 44100, end: on(2027, 5, 24), ageDays: 74},
	{id: "stanley-cup-game7-2027", category: "Sports", icon: "🏒",
		question:    "Will the 2027 Stanley Cup Final go to Game 7?",
		description: "Resolves YES if a Game 7 of the 2027 Stanley Cup Final is played to completion. Resolves NO if either team wins the series in six games or fewer.",
		tags:        []string{"nhl", "stanley cup", "hockey"}, tickers: []string{},
		yes: 0.21, votes: 2860, end: on(2027, 6, 30), ageDays: 12},

	// ---------- World ----------
	{id: "eu-dma-fine-2027", category: "World", icon: "🇪🇺",
		question:    "Will the EU issue a €1B+ Digital Markets Act fine before Jul 1, 2027?",
		description: "Resolves YES if the European Commission announces a single fine of at least €1 billion under the Digital Markets Act before Jul 1, 2027. Fines under other laws, such as EU competition rules, do not count.",
		tags:        []string{"eu", "dma", "antitrust", "big tech"}, tickers: []string{"GOOGL", "AAPL", "META", "MSFT"},
		yes: 0.33, votes: 8900, end: on(2027, 7, 1), ageDays: 49},
	{id: "opec-cut-q1-2027", category: "World", icon: "🛢️",
		question:    "Will OPEC+ announce a new output cut before Apr 1, 2027?",
		description: "Resolves YES if OPEC+ officially announces a reduction in its collective or voluntary production targets before Apr 1, 2027. Pausing planned increases does not count as a cut.",
		tags:        []string{"opec", "oil", "crude", "energy"}, tickers: []string{"USO"},
		yes: 0.27, votes: 13400, end: on(2027, 4, 1), ageDays: 36},
	{id: "china-gdp-target-2027", category: "World", icon: "🇨🇳",
		question:    "China's 2027 GDP growth target?",
		description: "Resolves to the bucket matching the GDP growth target in the Government Work Report delivered at the March 2027 National People's Congress. A stated range resolves to '4.5% to 5%' only if it spans exactly that range.",
		tags:        []string{"china", "gdp", "npc", "growth"}, tickers: []string{"FXI", "USO"},
		labels: []string{"Around 5%", "4.5% to 5%", "Around 4.5%", "Below 4.5%"},
		probs:  []float64{0.31, 0.37, 0.22, 0.10}, votes: 5600, end: on(2027, 3, 6), ageDays: 28},

	// ---------- Culture ----------
	{id: "tga-2026-goty-publisher", category: "Culture", icon: "🎮", trending: true,
		question:    "Which publisher will win Game of the Year at The Game Awards 2026?",
		description: "Resolves to the publisher of the game named Game of the Year at The Game Awards ceremony in December 2026. 'Independent studio' covers self-published games from studios not owned by a platform holder or major publisher.",
		tags:        []string{"gaming", "game awards", "goty", "nintendo"}, tickers: []string{"NTDOY", "SONY", "MSFT"},
		labels: []string{"Nintendo", "Sony Interactive", "Microsoft / Xbox", "Independent studio", "Other"},
		probs:  []float64{0.24, 0.21, 0.17, 0.23, 0.15}, votes: 27300, end: on(2026, 12, 11), ageDays: 20},
	{id: "oscars-non-english-2027", category: "Culture", icon: "🎬",
		question:    "Will a non-English-language film win Best Picture at the 2027 Oscars?",
		description: "Resolves YES if the Best Picture winner at the 99th Academy Awards, scheduled for March 2027, is primarily in a language other than English. Resolves NO otherwise.",
		tags:        []string{"oscars", "academy awards", "film", "best picture"}, tickers: []string{"NFLX"},
		yes: 0.17, votes: 4300, end: on(2027, 3, 16), ageDays: 15},
	{id: "kpop-hot100-2027", category: "Culture", icon: "🎤",
		question:    "Will a K-pop act hit No. 1 on the Billboard Hot 100 before Jul 1, 2027?",
		description: "Resolves YES if a song credited primarily to a K-pop group or artist tops the Billboard Hot 100 on any chart dated before Jul 1, 2027. Songs that only feature a K-pop act as a guest do not count.",
		tags:        []string{"k-pop", "billboard", "music", "charts"}, tickers: []string{},
		yes: 0.36, votes: 19800, end: on(2027, 7, 1), ageDays: 39},
}
