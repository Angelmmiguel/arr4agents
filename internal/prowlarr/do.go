package prowlarr

import (
	"context"
	"fmt"

	"github.com/Angelmmiguel/arr4agents/internal/arr"
)

type grabArgs struct {
	GUID      string `json:"guid" required:"true" help:"guid of a release from query prowlarr search"`
	IndexerID int    `json:"indexer_id" required:"true" help:"indexer_id of the same release"`
}

func (p *prowlarr) grab(ctx context.Context, a grabArgs) (any, error) {
	var out struct {
		Title string `json:"title"`
	}
	if err := p.c.Post(ctx, "/search", nil, map[string]any{"guid": a.GUID, "indexerId": a.IndexerID}, &out); err != nil {
		if arr.IsNotFound(err) {
			return nil, fmt.Errorf("release not found: Prowlarr keeps search results for a short time. Search again with query prowlarr search and grab the new guid")
		}
		return nil, err
	}
	return map[string]any{
		"grabbed": out.Title,
		"next":    "the release was sent to the download client. Radarr, Sonarr or Lidarr only import it if the download client's category matches theirs",
	}, nil
}

type enableArgs struct {
	ID      int  `json:"id" required:"true" help:"indexer id from query prowlarr indexers"`
	Enabled bool `json:"enabled" required:"true"`
}

func (p *prowlarr) enable(ctx context.Context, a enableArgs) (any, error) {
	// Update the full resource so no other field changes.
	var indexer map[string]any
	path := fmt.Sprintf("/indexer/%d", a.ID)
	if err := p.c.Get(ctx, path, nil, &indexer); err != nil {
		if arr.IsNotFound(err) {
			return nil, fmt.Errorf("no indexer with id %d. Find ids with query prowlarr indexers", a.ID)
		}
		return nil, err
	}
	indexer["enable"] = a.Enabled
	var updated apiIndexer
	if err := p.c.Put(ctx, path, nil, indexer, &updated); err != nil {
		return nil, err
	}
	return map[string]any{"id": updated.ID, "name": updated.Name, "enabled": updated.Enable}, nil
}

func (p *prowlarr) sync(ctx context.Context, _ struct{}) (any, error) {
	cmd, err := p.c.Command(ctx, map[string]any{"name": "ApplicationIndexerSync"})
	if err != nil {
		return nil, err
	}
	return map[string]any{"command_id": cmd.ID, "status": cmd.Status}, nil
}
