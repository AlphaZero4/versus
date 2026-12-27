package sources

import (
	"context"
	"errors"
	"net/url"
	"strings"

	"versus/internal/model"
)

const gdeltAPI = "https://api.gdeltproject.org/api/v2/doc/doc"

// gdeltPlugin searches GDELT, a free index of news sites worldwide. GDELT asks for
// at most one request every 5 seconds, which the manager keeps to (hostGap).
type gdeltPlugin struct{ json *jsonPlugin }

func init() { Register(&gdeltPlugin{json: newJSONPlugin()}) }

func (p *gdeltPlugin) Kind() model.SourceKind {
	return model.SourceKind{
		Kind:        "gdelt",
		Label:       "Worldwide news search (GDELT)",
		Description: "Follows any topic across news sites worldwide, using the free GDELT Project index. No key needed.",
		Pull:        true,
		Fields: []model.SourceField{{
			Key:         "query",
			Label:       "Search words",
			Placeholder: `"interest rates" sourcelang:english`,
			Help:        `Quotes for exact phrases, (a OR b) for alternatives. Add sourcelang:english or sourcecountry:india to narrow it.`,
			Required:    true,
		}},
	}
}

func (p *gdeltPlugin) Validate(src model.DataSource) error {
	if len(strings.TrimSpace(src.Options["query"])) < 3 {
		return errors.New("search words are required (at least 3 characters)")
	}
	return nil
}

func (p *gdeltPlugin) Fetch(ctx context.Context, src model.DataSource) ([]model.NewsItem, error) {
	src.URL = gdeltAPI + "?" + url.Values{
		"query": {src.Options["query"]}, "mode": {"artlist"}, "format": {"json"},
		"sort": {"datedesc"}, "timespan": {"1d"}, "maxrecords": {"75"},
	}.Encode()
	src.Options = map[string]string{"itemsPath": "articles", "dateField": "seendate", "imageField": "socialimage", "sourceField": "domain"}
	return p.json.Fetch(ctx, src)
}
