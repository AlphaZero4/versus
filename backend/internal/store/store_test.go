package store

import (
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"versus/internal/model"
)

const openMarket = "fed-cuts-h1-2027" // multi: none, one, two, three-or-more

func open(t *testing.T, now time.Time, path string) *Store {
	t.Helper()
	s, err := New(now, path)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func vote(t *testing.T, s *Store, market, outcome string, stake int) model.VoteResponse {
	t.Helper()
	r, err := s.Vote(market, model.VoteRequest{UserID: "me", OutcomeID: outcome, Stake: stake})
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestNothingIsMadeUp(t *testing.T) {
	now := time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)
	s := open(t, now, "")
	if n := len(s.Leaderboard()) + len(s.Trends("")) + len(s.News("", "", "", 0)); n != 0 {
		t.Errorf("%d users, topics or news items before anyone did anything", n)
	}
	list := s.ListMarkets("", "", "", 0)
	closed := 0
	for i, m := range list {
		if m.TotalVotes != 0 || m.Volume24h != 0 || m.Change24h != 0 || m.Trending {
			t.Errorf("%s has made-up activity: %+v", m.ID, m)
		}
		for _, o := range m.Outcomes {
			if d := o.Probability - 1/float64(len(m.Outcomes)); d > 0.001 || d < -0.001 {
				t.Errorf("%s starts at %v for %s, want even odds", m.ID, o.Probability, o.ID)
			}
		}
		if m.Status == "closed" {
			closed++
			if !m.EndDate.Before(now) {
				t.Errorf("%s closed before its end date %v", m.ID, m.EndDate)
			}
		} else if i > 0 && list[i-1].Status == "closed" {
			t.Errorf("%s is listed after a question that ended", m.ID)
		}
	}
	if closed != 2 { // the December Fed meeting and The Game Awards
		t.Errorf("%d closed questions on 27 Dec 2026, want 2", closed)
	}
	if fed, _ := s.Market("fed-cut-dec-2026"); !fed.EndDate.Equal(time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("the December Fed question ends %v; it must be the date in the question", fed.EndDate)
	}
	for _, sig := range s.Signals("", "") {
		if sig.Votes != 0 || sig.Conviction != 0 || sig.Score != 0 {
			t.Errorf("signal without votes or news: %+v", sig)
		}
	}
}

func TestVotesSurviveRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "data", "votes.jsonl")
	s := open(t, time.Now(), path)
	vote(t, s, openMarket, "two", 60)
	last := vote(t, s, openMarket, "one", 40)

	check := func(name string, s *Store) {
		t.Helper()
		m, _ := s.Market(openMarket)
		u, _ := s.GetOrCreateUser("me")
		votes := s.UserVotes("me")
		if m.TotalVotes != 2 || m.Volume24h != 2 || m.Outcomes[2].Probability != last.Market.Outcomes[2].Probability ||
			u.Points != startingPoints-100 || len(votes) != 2 || votes[0].ID != last.Vote.ID || votes[0].ProbabilityAtVote != last.Vote.ProbabilityAtVote {
			t.Errorf("%s: market %+v, user %+v, votes %+v", name, m, u, votes)
		}
	}
	check("after a restart", open(t, time.Now(), path))

	// Stopped in the middle of writing a vote: the good ones stay, and the next one is not lost with it.
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	f.WriteString(`{"vote":{"id":"v-3","mark`)
	f.Close()
	s = open(t, time.Now(), path)
	check("after a damaged line", s)
	vote(t, s, openMarket, "none", 1)
	if m, _ := open(t, time.Now(), path).Market(openMarket); m.TotalVotes != 3 {
		t.Errorf("%d votes after voting past a damaged line, want 3", m.TotalVotes)
	}
}

func TestVotesKeptWithoutFiles(t *testing.T) {
	var saved []byte
	full := false
	save := func(line []byte) error {
		if full {
			return errors.New("storage is full")
		}
		saved = append(saved, line...)
		return nil
	}
	vote(t, NewSaved(time.Now(), nil, save), openMarket, "two", 5)
	s := NewSaved(time.Now(), saved, save)
	if m, _ := s.Market(openMarket); m.TotalVotes != 1 || len(s.UserVotes("me")) != 1 {
		t.Errorf("%d votes after a reload, want 1", m.TotalVotes)
	}
	full = true
	if _, err := s.Vote(openMarket, model.VoteRequest{UserID: "me", OutcomeID: "two", Stake: 5}); err == nil {
		t.Error("want an error when the vote cannot be saved")
	}
}

func TestVoteThatCannotBeSavedDoesNotCount(t *testing.T) {
	s := open(t, time.Now(), filepath.Join(t.TempDir(), "votes.jsonl"))
	s.votesFile.Close()
	if _, err := s.Vote(openMarket, model.VoteRequest{UserID: "me", OutcomeID: "two", Stake: 5}); err == nil {
		t.Fatal("want an error")
	}
	if m, _ := s.Market(openMarket); m.TotalVotes != 0 || len(s.UserVotes("me")) != 0 {
		t.Error("the vote was counted although it is not on disk")
	}
}

func TestEndedQuestionsTakeNoVotes(t *testing.T) {
	s := open(t, time.Now(), "")
	s.markets[openMarket].m.EndDate = time.Now().Add(-time.Second) // ended since the last refresh
	_, err := s.Vote(openMarket, model.VoteRequest{UserID: "me", OutcomeID: "two", Stake: 5})
	var se *Error
	if !errors.As(err, &se) || se.Status != http.StatusConflict {
		t.Errorf("err = %v, want 409", err)
	}
}

func TestDailyFiguresExpire(t *testing.T) {
	s := open(t, time.Now(), "")
	vote(t, s, openMarket, "none", 100)
	if m, _ := s.Market(openMarket); m.Volume24h != 1 || m.Change24h <= 0 {
		t.Fatalf("after a vote: %+v", m)
	}
	s.refresh(time.Now().Add(25 * time.Hour))
	if m, _ := s.Market(openMarket); m.Volume24h != 0 || m.Change24h != 0 || m.TotalVotes != 1 {
		t.Errorf("a day later: %+v", m)
	}
}

func TestHistoryStartsWithEarlierOdds(t *testing.T) {
	s := open(t, time.Now(), "")
	pts, err := s.History(openMarket, "1d")
	if err != nil || len(pts) != 1 || pts[0].P["one"] != 0.25 || time.Since(pts[0].T) > 25*time.Hour {
		t.Errorf("a quiet day = %+v, %v; want the odds that already held", pts, err)
	}
}

func TestNewsKeepsItsFirstTime(t *testing.T) {
	now := time.Now().UTC()
	s := open(t, now, "")
	n := article("a.com", "A page without a date", now.Add(-time.Hour), 0)
	s.UpsertNews("a", []model.NewsItem{n})
	n.PublishedAt, n.Summary = now, "updated" // the next fetch
	s.UpsertNews("a", []model.NewsItem{n})
	if got := s.News("", "", "", 0); len(got) != 1 || !got[0].PublishedAt.Equal(now.Add(-time.Hour)) || got[0].Summary != "updated" {
		t.Errorf("got %+v", got)
	}
	n.Title = "The next release at the same address"
	s.UpsertNews("a", []model.NewsItem{n})
	if got := s.News("", "", "", 0); len(got) != 1 || !got[0].PublishedAt.Equal(now) {
		t.Errorf("a new headline kept the old time: %+v", got)
	}
}

func TestSignalCountsAStoryOnce(t *testing.T) {
	now := time.Now().UTC()
	s := open(t, now, "")
	add := func(site, title string, ago time.Duration, sentiment float64) {
		n := article(site, title, now.Add(-ago), sentiment)
		n.RelatedMarketIDs = []string{openMarket}
		s.UpsertNews(site, []model.NewsItem{n})
	}
	add("a.com", "Fed officials signal two rate cuts in 2027", 2*time.Hour, 0.6)
	add("b.com", "Fed officials signal two rate cuts for 2027", 3*time.Hour, 0.6)
	add("c.com", "Officials at Fed signal two rate cuts in 2027", 4*time.Hour, 0.6)
	signal := func() model.Signal {
		all := s.Signals("", "")
		return all[slices.IndexFunc(all, func(sig model.Signal) bool { return sig.MarketID == openMarket })]
	}
	if sig := signal(); sig.NewsSentiment != 0.6 || sig.Score != 0 || sig.Direction != "NEUTRAL" {
		t.Errorf("good news and no votes: %+v; want the sentiment shown but no direction", sig)
	}
	add("d.com", "Payroll growth collapses to weakest level since the pandemic", time.Hour, -0.6)
	if sig := signal(); sig.NewsSentiment != 0 {
		t.Errorf("sentiment %v; one good and one bad story must cancel out, whoever repeats them", sig.NewsSentiment)
	}
}
