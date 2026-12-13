package seed

import (
	"sort"
	"time"

	"versus/internal/model"
)

// Fictional publishers used by the "sample" data source.
const (
	versusWire   = "Versus Wire"
	ledgerDaily  = "Ledger Daily"
	macroMonitor = "Macro Monitor"
	circuit      = "Circuit"
	capitolBrief = "Capitol Brief"
	pitchside    = "Pitchside"
	globeDesk    = "Globe Desk"
)

// newsSpec is the authoring form of a sample article; ago is minutes before now.
type newsSpec struct {
	id, source, category string
	ago                  int
	sentiment            float64
	title, summary       string
	tickers, markets     []string
}

// News returns 40 sample articles (SourceID "sample"), newest first. Every
// market is referenced by at least one article.
func News(now time.Time) []model.NewsItem {
	out := make([]model.NewsItem, 0, len(newsSpecs))
	for _, s := range newsSpecs {
		out = append(out, model.NewsItem{
			ID:               "sample-" + s.id,
			SourceID:         "sample",
			Title:            s.title,
			Source:           s.source,
			URL:              "https://example.com/news/" + s.id,
			Summary:          s.summary,
			Category:         s.category,
			PublishedAt:      now.Add(-time.Duration(s.ago) * time.Minute),
			Sentiment:        s.sentiment,
			Tickers:          clone(s.tickers),
			RelatedMarketIDs: clone(s.markets),
		})
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].PublishedAt.After(out[j].PublishedAt) })
	return out
}

var newsSpecs = []newsSpec{
	// ---------- Politics ----------
	{id: "funding-deadline-preview", source: capitolBrief, category: "Politics", ago: 14, sentiment: -0.15,
		title:   "What to watch as the next federal funding deadline nears",
		summary: "Appropriators face a crowded calendar before the January deadline, and analysts see a short-term stopgap as the most likely path. A lapse would be the first funding test for the incoming Congress.",
		tickers: []string{"SPY", "TLT"}, markets: []string{"shutdown-before-feb-2027"}},
	{id: "shutdown-market-playbook", source: macroMonitor, category: "Politics", ago: 380, sentiment: -0.1,
		title:   "How markets have traded through past government shutdowns",
		summary: "Equities have historically shrugged off shutdowns within weeks, but delayed economic data can cloud the Fed's outlook. Strategists say T-bills maturing near the deadline are the pressure point.",
		tickers: []string{"SPY", "TLT"}, markets: []string{"shutdown-before-feb-2027", "spx-record-dec-2026"}},
	{id: "ai-preemption-explainer", source: capitolBrief, category: "Politics", ago: 95, sentiment: 0.2,
		title:   "Explainer: what a federal AI preemption law would change",
		summary: "A single national standard would override the growing patchwork of state AI rules. Industry groups back the idea, while state attorneys general are pushing back.",
		tickers: []string{"NVDA", "MSFT", "GOOGL"}, markets: []string{"federal-ai-law-2027", "top-ai-lab-mar-2027"}},
	{id: "affordability-polling", source: capitolBrief, category: "Politics", ago: 1260, sentiment: -0.25,
		title:   "Pollsters expect cost-of-living worries to stay front and center",
		summary: "Survey researchers expect affordability to remain near the top of voters' concerns into 2027, challenging dissatisfaction with government as the most-cited problem.",
		tickers: []string{}, markets: []string{"gallup-top-issue-mar-2027", "cpi-below-2-5-feb-2027"}},
	{id: "min-wage-long-shot", source: capitolBrief, category: "Politics", ago: 2310, sentiment: -0.4,
		title:   "Federal minimum wage increase remains a long shot",
		summary: "With roughly 30 states already above the $7.25 federal floor, advocates see little momentum for a national increase before the next budget cycle.",
		tickers: []string{}, markets: []string{"min-wage-hike-2027"}},

	// ---------- Crypto ----------
	{id: "btc-etf-flows-watch", source: ledgerDaily, category: "Crypto", ago: 6, sentiment: 0.45,
		title:   "Bitcoin ETF flows in focus as year-end price targets diverge",
		summary: "Desks are watching spot ETF flow data for signs of renewed institutional demand into December. Options positioning shows interest clustered around the $150K strike.",
		tickers: []string{"BTC-USD", "COIN", "MSTR"}, markets: []string{"btc-150k-dec-2026", "btc-range-mar-2027"}},
	{id: "btc-vol-compression", source: ledgerDaily, category: "Crypto", ago: 140, sentiment: 0.05,
		title:   "Bitcoin volatility compresses ahead of December options expiry",
		summary: "Implied volatility has drifted lower, a setup that has preceded sharp moves in past cycles. Analysts are split on which way the break comes.",
		tickers: []string{"BTC-USD"}, markets: []string{"btc-150k-dec-2026", "btc-range-mar-2027"}},
	{id: "eth-upgrade-roadmap", source: ledgerDaily, category: "Crypto", ago: 520, sentiment: 0.35,
		title:   "Ethereum developers sketch the next upgrade timeline",
		summary: "Core developers discussed scheduling for the next network upgrade, which targets cheaper data for rollups. Traders see it as a possible 2027 catalyst for ETH.",
		tickers: []string{"ETH-USD"}, markets: []string{"eth-5k-mar-2027"}},
	{id: "stablecoin-supply-growth", source: ledgerDaily, category: "Crypto", ago: 33, sentiment: 0.55,
		title:   "Stablecoin supply growth puts $400B in view",
		summary: "Payment firms and fintech apps are driving steady stablecoin issuance, and analysts see a $400B total supply as reachable in 2027.",
		tickers: []string{"COIN", "ETH-USD"}, markets: []string{"stablecoin-400b-2027", "eth-5k-mar-2027"}},
	{id: "crypto-treasury-premiums", source: ledgerDaily, category: "Crypto", ago: 1720, sentiment: -0.45,
		title:   "Corporate bitcoin treasuries face a test as premiums shrink",
		summary: "Companies that hold bitcoin on their balance sheets are trading closer to the value of their holdings, which could slow new buying into year-end.",
		tickers: []string{"BTC-USD", "MSTR"}, markets: []string{"btc-150k-dec-2026", "btc-range-mar-2027"}},
	{id: "eth-staking-funds", source: ledgerDaily, category: "Crypto", ago: 890, sentiment: 0.4,
		title:   "Advisors warm to yield-bearing ether funds",
		summary: "Wealth platforms say staking-enabled ether products are becoming a default crypto allocation, a potential tailwind for ETH demand in 2027.",
		tickers: []string{"ETH-USD", "COIN"}, markets: []string{"eth-5k-mar-2027", "stablecoin-400b-2027"}},

	// ---------- Economy ----------
	{id: "fed-december-preview", source: macroMonitor, category: "Economy", ago: 3, sentiment: 0.3,
		title:   "Fed December preview: the cut matters less than the dots",
		summary: "Futures lean toward a December rate cut, but the Fed's updated projections will set the tone for how far easing runs in 2027.",
		tickers: []string{"TLT", "SPY", "DXY"}, markets: []string{"fed-cut-dec-2026", "fed-cuts-h1-2027"}},
	{id: "fed-officials-divided", source: macroMonitor, category: "Economy", ago: 210, sentiment: -0.15,
		title:   "Fed officials divided on the pace of 2027 easing",
		summary: "Some policymakers argue for patience while others point to a cooling labor market, widening the range of outcomes for next year's rate path.",
		tickers: []string{"TLT", "DXY"}, markets: []string{"fed-cuts-h1-2027", "fed-cut-dec-2026", "unemployment-5pct-2027"}},
	{id: "shelter-inflation-cooling", source: macroMonitor, category: "Economy", ago: 640, sentiment: 0.25,
		title:   "Economists see shelter inflation cooling into early 2027",
		summary: "Slower rent growth is expected to pull headline CPI lower over the winter, though tariff pass-through remains a wildcard.",
		tickers: []string{"TLT", "GLD"}, markets: []string{"cpi-below-2-5-feb-2027", "fed-cuts-h1-2027"}},
	{id: "unemployment-ceiling", source: macroMonitor, category: "Economy", ago: 1450, sentiment: -0.3,
		title:   "How high can unemployment rise without a recession?",
		summary: "Forecasters expect the jobless rate to edge up as hiring slows, but few see a jump to 5% without a demand shock.",
		tickers: []string{"SPY", "TLT"}, markets: []string{"unemployment-5pct-2027", "fed-cuts-h1-2027"}},
	{id: "dollar-rate-path", source: macroMonitor, category: "Economy", ago: 2050, sentiment: 0.2,
		title:   "Dollar outlook softens as markets price a lower rate path",
		summary: "Currency strategists expect the dollar to drift lower if the Fed keeps easing, a backdrop that would support gold and emerging-market assets.",
		tickers: []string{"DXY", "GLD"}, markets: []string{"fed-cut-dec-2026", "china-gdp-target-2027"}},
	{id: "tariff-goods-inflation", source: macroMonitor, category: "Economy", ago: 2780, sentiment: -0.35,
		title:   "Tariff pass-through could keep goods inflation sticky",
		summary: "Retailers have room to pass more import costs on to shoppers, which could keep core goods prices firm into the spring CPI reports.",
		tickers: []string{"SPY", "TLT"}, markets: []string{"cpi-below-2-5-feb-2027"}},

	// ---------- Stocks ----------
	{id: "market-cap-crown", source: versusWire, category: "Stocks", ago: 55, sentiment: 0.3,
		title:   "The market-cap crown: who leads in mid-2027?",
		summary: "NVIDIA's lead hinges on data-center spending holding up, while Microsoft and Alphabet are counting on AI services revenue to close the gap.",
		tickers: []string{"NVDA", "MSFT", "GOOGL", "AAPL"}, markets: []string{"largest-company-jun-2027", "nvda-beat-feb-2027"}},
	{id: "december-record-odds", source: macroMonitor, category: "Stocks", ago: 310, sentiment: 0.2,
		title:   "Strategists weigh the odds of a December record for the S&P 500",
		summary: "Seasonality favors December gains, but stretched valuations and rate uncertainty could cap a year-end rally.",
		tickers: []string{"SPY", "QQQ"}, markets: []string{"spx-record-dec-2026", "vix-30-q1-2027"}},
	{id: "vix-hedging-demand", source: macroMonitor, category: "Stocks", ago: 960, sentiment: -0.4,
		title:   "Investors add first-quarter volatility hedges",
		summary: "Options desks report rising demand for VIX calls dated into the first quarter as investors hedge against policy and earnings surprises.",
		tickers: []string{"VIX", "SPY"}, markets: []string{"vix-30-q1-2027", "spx-record-dec-2026"}},
	{id: "apple-split-chatter", source: versusWire, category: "Stocks", ago: 1980, sentiment: 0.1,
		title:   "Another Apple stock split? Analysts say possible, not imminent",
		summary: "A higher share price makes another split plausible, analysts say, though the company has given no signal that it is considering one.",
		tickers: []string{"AAPL"}, markets: []string{"apple-split-2027", "largest-company-jun-2027"}},
	{id: "ai-capex-2027", source: versusWire, category: "Stocks", ago: 410, sentiment: 0.5,
		title:   "AI capex check: hyperscaler budgets for 2027",
		summary: "Cloud providers are expected to guide 2027 capital spending higher, a key input for chip and data-center stocks.",
		tickers: []string{"NVDA", "MSFT", "AMZN", "GOOGL", "META"}, markets: []string{"nvda-beat-feb-2027", "largest-company-jun-2027"}},

	// ---------- Tech ----------
	{id: "starship-refueling-explainer", source: circuit, category: "Tech", ago: 22, sentiment: 0.3,
		title:   "What a Starship refueling demo would prove",
		summary: "Transferring propellant between two ships in orbit is a prerequisite for NASA's lunar lander plans. Engineers say the timing depends on launch cadence.",
		tickers: []string{}, markets: []string{"starship-prop-transfer-2027"}},
	{id: "starship-cadence", source: circuit, category: "Tech", ago: 1130, sentiment: -0.05,
		title:   "Starship launch cadence is the variable to watch",
		summary: "Faster turnaround between flights would pull refueling tests forward, while any test anomaly could push them deeper into 2027.",
		tickers: []string{}, markets: []string{"starship-prop-transfer-2027"}},
	{id: "ai-leaderboard-shakeup", source: circuit, category: "Tech", ago: 75, sentiment: 0.4,
		title:   "AI leaderboard shake-up expected as labs ready new models",
		summary: "Several labs are expected to ship new frontier models over the winter, which could reshuffle the top of public leaderboards by spring.",
		tickers: []string{"GOOGL", "MSFT", "AMZN"}, markets: []string{"top-ai-lab-mar-2027", "federal-ai-law-2027"}},
	{id: "nvda-earnings-setup", source: circuit, category: "Tech", ago: 260, sentiment: 0.55,
		title:   "NVIDIA earnings setup: supply, not demand, is the constraint",
		summary: "Analysts expect another strong data-center quarter, with the size of any beat hinging on how quickly new systems ship.",
		tickers: []string{"NVDA", "QQQ"}, markets: []string{"nvda-beat-feb-2027", "largest-company-jun-2027"}},
	{id: "waymo-new-york-permits", source: circuit, category: "Tech", ago: 1590, sentiment: 0.15,
		title:   "Waymo's New York ambitions hinge on state permits",
		summary: "Alphabet's self-driving unit is eager to expand on the East Coast, but New York's permitting process remains the main hurdle to paid driverless rides.",
		tickers: []string{"GOOGL", "UBER", "TSLA"}, markets: []string{"waymo-nyc-2027"}},

	// ---------- Sports ----------
	{id: "super-bowl-crowd-odds", source: pitchside, category: "Sports", ago: 9, sentiment: 0.1,
		title:   "Crowd odds: the Super Bowl LXI field is wide open",
		summary: "Versus voters give no single team better than a one-in-six chance, and the 'any other team' bucket remains the favorite.",
		tickers: []string{}, markets: []string{"superbowl-lxi-winner"}},
	{id: "inglewood-super-bowl-prep", source: pitchside, category: "Sports", ago: 730, sentiment: 0.3,
		title:   "Inglewood prepares to host Super Bowl LXI",
		summary: "SoFi Stadium is set to host its second Super Bowl in February 2027, with local officials planning expanded transit and security operations.",
		tickers: []string{}, markets: []string{"superbowl-lxi-winner"}},
	{id: "nba-title-crowd-pick", source: pitchside, category: "Sports", ago: 180, sentiment: 0.2,
		title:   "Crowd backs Oklahoma City in early NBA title voting",
		summary: "Versus voters make the Thunder the top pick for the 2027 title, with Denver, New York and Cleveland bunched behind.",
		tickers: []string{}, markets: []string{"nba-champion-2027"}},
	{id: "epl-title-race", source: pitchside, category: "Sports", ago: 470, sentiment: 0.35,
		title:   "Premier League title race: Arsenal's crowd odds tick higher",
		summary: "Voters nudged Arsenal's title chances up this week, though most still expect the race to run deep into the spring.",
		tickers: []string{}, markets: []string{"arsenal-epl-2027"}},
	{id: "stanley-cup-game-7-history", source: pitchside, category: "Sports", ago: 2400, sentiment: 0,
		title:   "How often does the Stanley Cup Final go the distance?",
		summary: "Seven-game Finals are uncommon historically, and Versus voters price a 2027 Game 7 at roughly one in five.",
		tickers: []string{}, markets: []string{"stanley-cup-game7-2027"}},
	{id: "sports-markets-weekly", source: versusWire, category: "Sports", ago: 1010, sentiment: 0.4,
		title:   "Sports markets lead weekly crowd participation",
		summary: "Super Bowl and NBA title markets drew most sports votes on Versus this week, with Premier League interest climbing.",
		tickers: []string{}, markets: []string{"superbowl-lxi-winner", "nba-champion-2027", "arsenal-epl-2027"}},

	// ---------- World ----------
	{id: "eu-dma-enforcement", source: globeDesk, category: "World", ago: 120, sentiment: -0.45,
		title:   "EU digital-markets enforcement enters a tougher phase",
		summary: "Brussels has warned that repeat non-compliance could draw larger penalties, putting a first €1B-plus DMA fine within reach in 2027.",
		tickers: []string{"GOOGL", "AAPL", "META"}, markets: []string{"eu-dma-fine-2027", "largest-company-jun-2027"}},
	{id: "opec-meeting-preview", source: globeDesk, category: "World", ago: 45, sentiment: -0.2,
		title:   "OPEC+ meeting preview: are cuts back on the table?",
		summary: "Delegates are weighing whether to pause output increases as inventories build, with some members pushing for a fresh cut early next year.",
		tickers: []string{"USO"}, markets: []string{"opec-cut-q1-2027"}},
	{id: "china-growth-target-debate", source: globeDesk, category: "World", ago: 820, sentiment: -0.1,
		title:   "Beijing's 2027 growth target: economists expect a lower bar",
		summary: "Policy advisers are debating a target range rather than a single number, a shift that would leave room for structural reforms.",
		tickers: []string{"FXI", "USO"}, markets: []string{"china-gdp-target-2027", "opec-cut-q1-2027"}},
	{id: "oil-demand-outlook", source: globeDesk, category: "World", ago: 2620, sentiment: -0.5,
		title:   "Oil demand outlook dims on slower Chinese growth",
		summary: "Forecasters see softer demand growth in 2027, adding pressure on producers to defend prices.",
		tickers: []string{"USO", "FXI"}, markets: []string{"opec-cut-q1-2027", "china-gdp-target-2027"}},

	// ---------- Culture ----------
	{id: "game-awards-preview", source: versusWire, category: "Culture", ago: 18, sentiment: 0.45,
		title:   "The Game Awards 2026: an unusually open GOTY race",
		summary: "With major releases from Nintendo and Sony and strong showings from independent studios, voters see no clear Game of the Year favorite.",
		tickers: []string{"NTDOY", "SONY", "MSFT"}, markets: []string{"tga-2026-goty-publisher"}},
	{id: "oscars-international-watch", source: versusWire, category: "Culture", ago: 1340, sentiment: 0.2,
		title:   "Oscars watch: can an international film take Best Picture?",
		summary: "Non-English-language Best Picture winners remain rare, but the Academy's increasingly global membership keeps the door open.",
		tickers: []string{"NFLX"}, markets: []string{"oscars-non-english-2027"}},
	{id: "kpop-hot-100-push", source: versusWire, category: "Culture", ago: 560, sentiment: 0.3,
		title:   "K-pop's Hot 100 push hinges on streaming and radio",
		summary: "Labels are timing global releases to maximize first-week streams, but radio airplay remains the hardest hurdle for a No. 1.",
		tickers: []string{}, markets: []string{"kpop-hot100-2027"}},
}
