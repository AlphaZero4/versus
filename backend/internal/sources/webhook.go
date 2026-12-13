package sources

import (
	"context"

	"versus/internal/model"
)

// webhookPlugin is push-only: a scraper or service POSTs items to
// /api/sources/{id}/ingest. If Options["secret"] is set, requests must carry it
// in the X-Versus-Secret header.
type webhookPlugin struct{}

func init() { Register(webhookPlugin{}) }

func (webhookPlugin) Kind() model.SourceKind {
	return model.SourceKind{
		Kind:        "webhook",
		Label:       "Webhook (push)",
		Description: "Your scraper or service POSTs JSON items to /api/sources/{id}/ingest whenever it has news. Nothing is polled.",
		Pull:        false,
		Fields: []model.SourceField{{
			Key:         "secret",
			Label:       "Shared secret",
			Placeholder: "optional",
			Help:        "If set, ingest requests must send it in the X-Versus-Secret header.",
		}},
	}
}

func (webhookPlugin) Validate(model.DataSource) error { return nil }

func (webhookPlugin) Fetch(context.Context, model.DataSource) ([]model.NewsItem, error) {
	return nil, nil
}
