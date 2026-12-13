package sources

import (
	"context"
	"time"

	"versus/internal/model"
	"versus/internal/seed"
)

// samplePlugin serves the built-in demo headlines so the app works offline.
type samplePlugin struct{}

func init() { Register(samplePlugin{}) }

func (samplePlugin) Kind() model.SourceKind {
	return model.SourceKind{
		Kind:        "sample",
		Label:       "Sample feed (demo)",
		Description: "Built-in demo headlines so Versus works offline. Disable it once real sources are flowing.",
		Pull:        true,
		Fields:      []model.SourceField{},
	}
}

func (samplePlugin) Validate(model.DataSource) error { return nil }

func (samplePlugin) Fetch(context.Context, model.DataSource) ([]model.NewsItem, error) {
	return seed.News(time.Now()), nil
}
