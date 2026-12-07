// Package lidarr implements the Lidarr actions.
package lidarr

import (
	"context"
	"fmt"
	"time"

	"github.com/Angelmmiguel/arr4agents/internal/arr"
	"github.com/Angelmmiguel/arr4agents/internal/config"
	"github.com/Angelmmiguel/arr4agents/internal/registry"
)

// Name of the service.
const Name = "lidarr"

// apiPath is the Lidarr API prefix.
const apiPath = "/api/v1"

// now is replaced in tests.
var now = time.Now

type lidarr struct {
	c *arr.Client
}

// NewService creates the Lidarr service from its configuration.
func NewService(cfg *config.Service, userAgent string) *registry.Service {
	l := &lidarr{c: arr.NewClient(cfg.URL, apiPath, cfg.APIKey, userAgent, cfg.Timeout)}
	return &registry.Service{
		Name:     Name,
		Summary:  "music library manager: finds, downloads and organizes albums by artist",
		ReadOnly: cfg.ReadOnly,
		Check: func(ctx context.Context) error {
			return l.c.Get(ctx, "/system/status", nil, nil)
		},
		Actions: []registry.Action{
			registry.NewAction("status", "Version and health warnings of Lidarr", registry.Read, l.status),
			registry.NewAction("lookup", "Search for artists or albums by name to find their MusicBrainz id (mbid), including ones not in the library yet", registry.Read, l.lookup),
			registry.NewAction("library", "List artists in the library, with filters", registry.Read, l.library),
			registry.NewAction("artist", "Details of one artist in the library, with track counts and downloads in progress", registry.Read, l.artist),
			registry.NewAction("albums", "List the albums of an artist in the library, with filters", registry.Read, l.albums),
			registry.NewAction("wanted", "Monitored albums that were released but are not fully downloaded, across all artists", registry.Read, l.wanted),
			registry.NewAction("queue", "Downloads in progress, with their status and errors", registry.Read, l.queue),
			registry.NewAction("calendar", "Albums releasing soon for artists in the library", registry.Read, l.calendar),
			registry.NewAction("options", "Quality and metadata profiles, root folders, tags and add options, used by add", registry.Read, l.options),

			registry.NewAction("add", "Add an artist to the library and optionally search for their albums", registry.Write, l.add),
			registry.NewAction("remove", "Remove an artist from the library, optionally deleting their files", registry.Write, l.remove),
			registry.NewAction("search", "Ask Lidarr to search indexers for an artist or some albums", registry.Write, l.search),
			registry.NewAction("monitor", "Monitor or unmonitor an artist or some albums. Unmonitored items are not downloaded or upgraded", registry.Write, l.monitor),
		},
	}
}

func (l *lidarr) artistByID(ctx context.Context, id int) (*apiArtist, error) {
	var out apiArtist
	if err := l.c.Get(ctx, fmt.Sprintf("/artist/%d", id), nil, &out); err != nil {
		if arr.IsNotFound(err) {
			return nil, notFound(id)
		}
		return nil, err
	}
	return &out, nil
}

func notFound(id int) error {
	return fmt.Errorf("no artist with id %d in the library. Find ids with query lidarr library", id)
}
