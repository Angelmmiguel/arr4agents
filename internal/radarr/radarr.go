// Package radarr implements the Radarr actions.
package radarr

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/Angelmmiguel/arr4agents/internal/arr"
	"github.com/Angelmmiguel/arr4agents/internal/config"
	"github.com/Angelmmiguel/arr4agents/internal/registry"
)

// Name of the service.
const Name = "radarr"

// apiPath is the Radarr API prefix.
const apiPath = "/api/v3"

// now is replaced in tests.
var now = time.Now

type radarr struct {
	c *arr.Client
}

// NewService creates the Radarr service from its configuration.
func NewService(cfg *config.Service, userAgent string) *registry.Service {
	r := &radarr{c: arr.NewClient(cfg.URL, apiPath, cfg.APIKey, userAgent, cfg.Timeout)}
	return &registry.Service{
		Name:     Name,
		Summary:  "movie library manager: finds, downloads and organizes movies",
		ReadOnly: cfg.ReadOnly,
		Check: func(ctx context.Context) error {
			return r.c.Get(ctx, "/system/status", nil, nil)
		},
		Actions: []registry.Action{
			registry.NewAction("status", "Version and health warnings of Radarr", registry.Read, r.status),
			registry.NewAction("lookup", "Search for movies by title to find their tmdb_id, including movies not in the library yet", registry.Read, r.lookup),
			registry.NewAction("library", "List movies in the library, with filters", registry.Read, r.library),
			registry.NewAction("movie", "Details of one movie in the library, including its file and downloads in progress", registry.Read, r.movie),
			registry.NewAction("queue", "Downloads in progress, with their status and errors", registry.Read, r.queue),
			registry.NewAction("calendar", "Upcoming cinema, digital and physical releases of library movies", registry.Read, r.calendar),
			registry.NewAction("options", "Quality profiles, root folders and tags, used by add", registry.Read, r.options),

			registry.NewAction("add", "Add a movie to the library and optionally search for a download", registry.Write, r.add),
			registry.NewAction("remove", "Remove a movie from the library, optionally deleting its files", registry.Write, r.remove),
			registry.NewAction("search", "Ask Radarr to search indexers for a download of movies in the library", registry.Write, r.search),
			registry.NewAction("monitor", "Monitor or unmonitor a movie. Unmonitored movies are not downloaded or upgraded", registry.Write, r.monitor),
		},
	}
}

// date returns the date part of an ISO timestamp.
func date(ts string) string {
	if len(ts) >= 10 {
		return ts[:10]
	}
	return ts
}

func (r *radarr) profiles(ctx context.Context) ([]apiProfile, error) {
	var out []apiProfile
	err := r.c.Get(ctx, "/qualityprofile", nil, &out)
	return out, err
}

func (r *radarr) tags(ctx context.Context) ([]apiTag, error) {
	var out []apiTag
	err := r.c.Get(ctx, "/tag", nil, &out)
	return out, err
}

func (r *radarr) movieByID(ctx context.Context, id int) (*apiMovie, error) {
	var m apiMovie
	if err := r.c.Get(ctx, fmt.Sprintf("/movie/%d", id), nil, &m); err != nil {
		if arr.IsNotFound(err) {
			return nil, fmt.Errorf("no movie with id %d in the library. Find ids with query radarr library", id)
		}
		return nil, err
	}
	return &m, nil
}

func names[T any](items []T, name func(T) string) string {
	out := make([]string, len(items))
	for i, it := range items {
		out[i] = name(it)
	}
	return strings.Join(out, ", ")
}
