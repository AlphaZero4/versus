package store

import (
	"testing"
	"time"

	"versus/internal/model"
)

func article(site, title string, at time.Time, sentiment float64) model.NewsItem {
	return model.NewsItem{ID: site + title, Title: title, Source: site, URL: "https://www." + site + "/" + title,
		PublishedAt: at, Sentiment: sentiment, Category: "World"}
}

func TestSameStoryIsMerged(t *testing.T) {
	t0 := time.Date(2026, 12, 27, 8, 0, 0, 0, time.UTC)
	hour := func(h int) time.Time { return t0.Add(time.Duration(h) * time.Hour) }
	link := func(site, url string) model.NewsItem {
		return model.NewsItem{ID: site, Title: site, Source: site, URL: url, PublishedAt: t0}
	}
	for _, tc := range []struct {
		name string
		a, b model.NewsItem
		want int // stories
	}{
		{"same event, two sites", article("thehill.com", "US Navy warship spotted off the coast of Cuba", hour(0), 0),
			article("cnbc.com", "U.S. Navy warship spotted off Cuba as fears of a strike grow", hour(3), -0.3), 1},
		{"same address, tracking tags", link("a", "https://www.bbc.co.uk/news/1?at_medium=RSS&at_campaign=x"), link("b", "https://bbc.co.uk/news/1/"), 1},
		{"address differs in its id", link("a", "https://eia.gov/detail.php?id=1"), link("b", "https://eia.gov/detail.php?id=2"), 2},
		{"same site, similar headline", article("rbi.org.in", "Auction of 91-Day, 182-Day and 364-Day Treasury Bills", hour(0), 0),
			article("rbi.org.in", "Auction of 91-Day, 182-Day and 364-Day Treasury Bills results", hour(1), 0), 2},
		{"opposite moves", article("a.com", "Oil prices rise as Middle East tensions grow", hour(0), 0.3),
			article("b.com", "Oil prices fall as Middle East tensions ease", hour(20), -0.3), 2},
		{"different numbers", article("a.com", "Rupee moves to 92.71 against US dollar in early trade", hour(0), 0),
			article("b.com", "Rupee moves to 92.80 against US dollar in early trade", hour(20), 0), 2},
		{"too far apart", article("a.com", "Nepal helicopter crash near Lamabagar kills four", hour(0), 0),
			article("b.com", "Nepal helicopter crash near Lamabagar kills four", hour(40), 0), 2},
		{"one word swapped", article("a.com", "Bank of England holds interest rates steady", hour(0), 0),
			article("b.com", "Bank of Japan holds interest rates steady", hour(1), 0), 2},
		{"one word edited in a long headline", article("a.com", "At least 21 killed in stadium crush before French rapper's Cameroon concert", hour(0), 0),
			article("b.com", "At least 21 dead in stadium crush before French rapper's Cameroon concert", hour(1), 0), 1},
		{"three words in common", article("a.com", "Winter storms disrupt Christmas travel", hour(0), 0),
			article("b.com", "Storm disrupts holiday travel", hour(1), 0), 2},
	} {
		if got := len(groupStories([]*report{newReport(tc.a), newReport(tc.b)})); got != tc.want {
			t.Errorf("%s: %d stories, want %d", tc.name, got, tc.want)
		}
	}
}

func TestNewsListsOtherPublishers(t *testing.T) {
	now := time.Now().UTC()
	s := NewDemo(now)
	s.UpsertNews("hill", []model.NewsItem{article("thehill.com", "US Navy warship spotted off the coast of Cuba", now.Add(-3*time.Hour), -0.2)})
	s.UpsertNews("abc", []model.NewsItem{article("abcnews.com", "US Navy warship spotted near Cuba", now.Add(-2*time.Hour), -0.2)})
	s.UpsertNews("cnbc", []model.NewsItem{article("cnbc.com", "U.S. Navy warship spotted off Cuba as fears of a strike grow", now.Add(-time.Hour), -0.2)})

	got := s.News("", "", "", 0)
	if len(got) != 1 || got[0].Source != "cnbc.com" || len(got[0].AlsoIn) != 2 || got[0].AlsoIn[0].Source != "thehill.com" {
		t.Fatalf("news = %+v; want the newest report, then the others from first to last", got)
	}
	if got := s.News("", "", "hill", 0); len(got) != 1 || got[0].Source != "thehill.com" {
		t.Errorf("one source's news = %+v; want that source's own report", got)
	}
	if got := s.Search("warship strike").News; len(got) != 1 || got[0].Source != "cnbc.com" {
		t.Errorf("search = %+v; want the best match", got)
	}
	s.RemoveSourceNews("cnbc")
	if got := s.News("", "", "", 0); len(got) != 1 || got[0].Source != "abcnews.com" {
		t.Errorf("after removing a source: %+v", got)
	}
}
