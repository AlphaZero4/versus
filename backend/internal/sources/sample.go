package sources

import (
	"context"
	"time"

	"versus/internal/model"
	"versus/internal/seed"
)

// samplePlugin serves made-up headlines, so demo mode works offline.
type samplePlugin struct{}

// RegisterSample adds the sample feed. Only demo mode calls it: made-up
// headlines must never mix with real ones.
func RegisterSample() { Register(samplePlugin{}) }

func (samplePlugin) Kind() model.SourceKind {
	return model.SourceKind{
		Kind:        "sample",
		Label:       "Sample feed (demo)",
		Description: "Made-up headlines, so demo mode works offline.",
		Pull:        true,
		Fields:      []model.SourceField{},
	}
}

func (samplePlugin) Validate(model.DataSource) error { return nil }

func (samplePlugin) Fetch(context.Context, model.DataSource) ([]model.NewsItem, error) {
	return seed.News(time.Now()), nil
}
