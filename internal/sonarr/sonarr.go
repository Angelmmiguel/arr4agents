// Package sonarr implements the Sonarr actions.
package sonarr

import (
	"context"
	"fmt"
	"time"

	"github.com/Angelmmiguel/arr4agents/internal/arr"
	"github.com/Angelmmiguel/arr4agents/internal/config"
	"github.com/Angelmmiguel/arr4agents/internal/registry"
)

// Name of the service.
const Name = "sonarr"

// apiPath is the Sonarr API prefix, the same for Sonarr v3 and v4.
const apiPath = "/api/v3"

// now is replaced in tests.
var now = time.Now

type sonarr struct {
	c *arr.Client
}

// NewService creates the Sonarr service from its configuration.
func NewService(cfg *config.Service, userAgent string) *registry.Service {
	s := &sonarr{c: arr.NewClient(cfg.URL, apiPath, cfg.APIKey, userAgent, cfg.Timeout)}
	return &registry.Service{
		Name:     Name,
		Summary:  "TV series library manager: finds, downloads and organizes episodes",
		ReadOnly: cfg.ReadOnly,
		Check: func(ctx context.Context) error {
			return s.c.Get(ctx, "/system/status", nil, nil)
		},
		Actions: []registry.Action{
			registry.NewAction("status", "Version and health warnings of Sonarr", registry.Read, s.status),
			registry.NewAction("lookup", "Search for series by title to find their tvdb_id, including series not in the library yet", registry.Read, s.lookup),
			registry.NewAction("library", "List series in the library, with filters", registry.Read, s.library),
			registry.NewAction("series", "Details of one series in the library: seasons, episode counts and downloads in progress", registry.Read, s.series),
			registry.NewAction("episodes", "List the episodes of a series, with filters", registry.Read, s.episodes),
			registry.NewAction("wanted", "Monitored episodes that aired but are not downloaded, across all series", registry.Read, s.wanted),
			registry.NewAction("queue", "Downloads in progress, with their status and errors", registry.Read, s.queue),
			registry.NewAction("calendar", "Episodes airing soon for series in the library", registry.Read, s.calendar),
			registry.NewAction("options", "Quality profiles, root folders, tags and add options, used by add", registry.Read, s.options),

			registry.NewAction("add", "Add a series to the library and optionally search for its episodes", registry.Write, s.add),
			registry.NewAction("remove", "Remove a series from the library, optionally deleting its files", registry.Write, s.remove),
			registry.NewAction("search", "Ask Sonarr to search indexers for a series, some seasons or some episodes", registry.Write, s.search),
			registry.NewAction("monitor", "Monitor or unmonitor a series, some seasons or some episodes. Unmonitored items are not downloaded or upgraded", registry.Write, s.monitor),
		},
	}
}

func (s *sonarr) seriesByID(ctx context.Context, id int) (*apiSeries, error) {
	var out apiSeries
	if err := s.c.Get(ctx, fmt.Sprintf("/series/%d", id), nil, &out); err != nil {
		if arr.IsNotFound(err) {
			return nil, notFound(id)
		}
		return nil, err
	}
	return &out, nil
}

func notFound(id int) error {
	return fmt.Errorf("no series with id %d in the library. Find ids with query sonarr library", id)
}
