// Package prowlarr implements the Prowlarr actions.
package prowlarr

import (
	"context"

	"github.com/Angelmmiguel/arr4agents/internal/arr"
	"github.com/Angelmmiguel/arr4agents/internal/config"
	"github.com/Angelmmiguel/arr4agents/internal/registry"
)

// Name of the service.
const Name = "prowlarr"

// apiPath is the Prowlarr API prefix.
const apiPath = "/api/v1"

type prowlarr struct {
	c *arr.Client
}

// NewService creates the Prowlarr service from its configuration.
func NewService(cfg *config.Service, userAgent string) *registry.Service {
	p := &prowlarr{c: arr.NewClient(cfg.URL, apiPath, cfg.APIKey, userAgent, cfg.Timeout)}
	return &registry.Service{
		Name:     Name,
		Summary:  "indexer manager: searches torrent and usenet indexers and syncs them to the other *arr apps",
		ReadOnly: cfg.ReadOnly,
		Check: func(ctx context.Context) error {
			return p.c.Get(ctx, "/system/status", nil, nil)
		},
		Actions: []registry.Action{
			registry.NewAction("status", "Version and health warnings of Prowlarr", registry.Read, p.status),
			registry.NewAction("indexers", "List the indexers, with whether they are enabled or failing", registry.Read, p.indexers),
			registry.NewAction("stats", "Queries, grabs, failures and response times per indexer", registry.Read, p.stats),
			registry.NewAction("test", "Test indexers and report the ones that fail", registry.Read, p.test),
			registry.NewAction("applications", "The *arr apps Prowlarr syncs its indexers to", registry.Read, p.applications),
			registry.NewAction("search", "Search the indexers for releases. Results can be sent to the download client with do prowlarr grab", registry.Read, p.search),

			registry.NewAction("grab", "Send a release from query prowlarr search to the download client", registry.Write, p.grab),
			registry.NewAction("enable", "Enable or disable an indexer", registry.Write, p.enable),
			registry.NewAction("sync", "Sync the indexers to the connected *arr apps now", registry.Write, p.sync),
		},
	}
}

func (p *prowlarr) status(ctx context.Context, _ struct{}) (any, error) {
	return p.c.Status(ctx)
}
