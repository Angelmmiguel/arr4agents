package prowlarr

import (
	"cmp"
	"context"
	"fmt"
	"net/url"
	"slices"
	"strconv"

	"github.com/Angelmmiguel/arr4agents/internal/arr"
)

type apiIndexer struct {
	ID       int    `json:"id"`
	Name     string `json:"name"`
	Enable   bool   `json:"enable"`
	Protocol string `json:"protocol"`
	Privacy  string `json:"privacy"`
	Priority int    `json:"priority"`
	Tags     []int  `json:"tags"`
	Status   *struct {
		DisabledTill      string `json:"disabledTill"`
		MostRecentFailure string `json:"mostRecentFailure"`
	} `json:"status"`
}

type indexerItem struct {
	ID           int      `json:"id"`
	Name         string   `json:"name"`
	Enabled      bool     `json:"enabled"`
	Protocol     string   `json:"protocol,omitempty"`
	Privacy      string   `json:"privacy,omitempty"`
	Priority     int      `json:"priority"`
	Tags         []string `json:"tags,omitempty"`
	FailingUntil string   `json:"failing_until,omitempty"`
	LastFailure  string   `json:"last_failure,omitempty"`
}

func (p *prowlarr) indexers(ctx context.Context, _ struct{}) (any, error) {
	var list []apiIndexer
	if err := p.c.Get(ctx, "/indexer", nil, &list); err != nil {
		return nil, err
	}
	tags, err := p.c.Tags(ctx)
	if err != nil {
		return nil, err
	}
	items := make([]indexerItem, 0, len(list))
	for _, ix := range list {
		it := indexerItem{
			ID:       ix.ID,
			Name:     ix.Name,
			Enabled:  ix.Enable,
			Protocol: ix.Protocol,
			Privacy:  ix.Privacy,
			Priority: ix.Priority,
		}
		for _, t := range tags {
			if slices.Contains(ix.Tags, t.ID) {
				it.Tags = append(it.Tags, t.Label)
			}
		}
		if ix.Status != nil {
			it.FailingUntil = ix.Status.DisabledTill
			it.LastFailure = ix.Status.MostRecentFailure
		}
		items = append(items, it)
	}
	slices.SortStableFunc(items, func(x, y indexerItem) int { return cmp.Compare(x.Name, y.Name) })
	return map[string]any{"total": len(items), "items": items}, nil
}

type statsItem struct {
	ID            int    `json:"id"`
	Name          string `json:"name"`
	Queries       int    `json:"queries"`
	Grabs         int    `json:"grabs"`
	FailedQueries int    `json:"failed_queries"`
	FailedGrabs   int    `json:"failed_grabs"`
	AvgResponseMS int    `json:"avg_response_ms"`
}

func (p *prowlarr) stats(ctx context.Context, _ struct{}) (any, error) {
	var res struct {
		Indexers []struct {
			IndexerID             int    `json:"indexerId"`
			IndexerName           string `json:"indexerName"`
			AverageResponseTime   int    `json:"averageResponseTime"`
			NumberOfQueries       int    `json:"numberOfQueries"`
			NumberOfGrabs         int    `json:"numberOfGrabs"`
			NumberOfFailedQueries int    `json:"numberOfFailedQueries"`
			NumberOfFailedGrabs   int    `json:"numberOfFailedGrabs"`
		} `json:"indexers"`
	}
	if err := p.c.Get(ctx, "/indexerstats", nil, &res); err != nil {
		return nil, err
	}
	items := make([]statsItem, 0, len(res.Indexers))
	for _, s := range res.Indexers {
		items = append(items, statsItem{
			ID:            s.IndexerID,
			Name:          s.IndexerName,
			Queries:       s.NumberOfQueries,
			Grabs:         s.NumberOfGrabs,
			FailedQueries: s.NumberOfFailedQueries,
			FailedGrabs:   s.NumberOfFailedGrabs,
			AvgResponseMS: s.AverageResponseTime,
		})
	}
	return map[string]any{"items": items}, nil
}

type testArgs struct {
	IDs []int `json:"ids" help:"indexer ids from query prowlarr indexers; default: every enabled indexer"`
}

type testResult struct {
	ID    int    `json:"id"`
	Name  string `json:"name,omitempty"`
	OK    bool   `json:"ok"`
	Error string `json:"error,omitempty"`
}

func (p *prowlarr) test(ctx context.Context, a testArgs) (any, error) {
	var list []map[string]any
	if err := p.c.Get(ctx, "/indexer", nil, &list); err != nil {
		return nil, err
	}
	byID := map[int]map[string]any{}
	for _, ix := range list {
		id, _ := ix["id"].(float64)
		byID[int(id)] = ix
	}

	ids := a.IDs
	if len(ids) == 0 {
		for _, ix := range list {
			if enabled, _ := ix["enable"].(bool); enabled {
				id, _ := ix["id"].(float64)
				ids = append(ids, int(id))
			}
		}
		slices.Sort(ids)
	}

	results := []testResult{}
	failed := 0
	for _, id := range ids {
		ix, ok := byID[id]
		if !ok {
			return nil, fmt.Errorf("no indexer with id %d. Find ids with query prowlarr indexers", id)
		}
		name, _ := ix["name"].(string)
		res := testResult{ID: id, Name: name, OK: true}
		// Each indexer is tested on its own so one failure doesn't hide the others.
		if err := p.c.Post(ctx, "/indexer/test", url.Values{"forceTest": {"true"}}, ix, nil); err != nil {
			if ctx.Err() != nil {
				return nil, err
			}
			res.OK, res.Error = false, err.Error()
			failed++
		}
		results = append(results, res)
	}
	return map[string]any{"tested": len(results), "failed": failed, "items": results}, nil
}

type applicationItem struct {
	ID             int      `json:"id"`
	Name           string   `json:"name"`
	Implementation string   `json:"implementation"`
	SyncLevel      string   `json:"sync_level"`
	Tags           []string `json:"tags,omitempty"`
}

func (p *prowlarr) applications(ctx context.Context, _ struct{}) (any, error) {
	var apps []struct {
		ID             int    `json:"id"`
		Name           string `json:"name"`
		Implementation string `json:"implementation"`
		SyncLevel      string `json:"syncLevel"`
		Tags           []int  `json:"tags"`
	}
	if err := p.c.Get(ctx, "/applications", nil, &apps); err != nil {
		return nil, err
	}
	items := make([]applicationItem, 0, len(apps))
	for _, app := range apps {
		labels, err := p.c.TagLabels(ctx, app.Tags)
		if err != nil {
			return nil, err
		}
		items = append(items, applicationItem{ID: app.ID, Name: app.Name, Implementation: app.Implementation, SyncLevel: app.SyncLevel, Tags: labels})
	}
	return map[string]any{"items": items}, nil
}

type searchArgs struct {
	Term       string `json:"term" required:"true" help:"text to search for, e.g. a title and year"`
	Type       string `json:"type" enum:"search,movie,tvsearch,music,book" default:"search" help:"search type; specific types use the indexers' media-aware search"`
	Categories []int  `json:"categories" help:"Newznab category ids, e.g. 2000 movies, 5000 TV, 3000 audio, 7000 books"`
	IndexerIDs []int  `json:"indexer_ids" help:"indexer ids from query prowlarr indexers; default: all enabled indexers"`
	Sort       string `json:"sort" enum:"seeders,size,age" default:"seeders" help:"seeders and size sort largest first, age newest first"`
	Limit      int    `json:"limit" default:"20"`
	Offset     int    `json:"offset" default:"0"`
}

type apiRelease struct {
	GUID       string  `json:"guid"`
	IndexerID  int     `json:"indexerId"`
	Indexer    string  `json:"indexer"`
	Title      string  `json:"title"`
	Size       int64   `json:"size"`
	Age        int     `json:"age"`
	AgeHours   float64 `json:"ageHours"`
	Seeders    *int    `json:"seeders"`
	Leechers   *int    `json:"leechers"`
	Grabs      *int    `json:"grabs"`
	Protocol   string  `json:"protocol"`
	Categories []struct {
		Name string `json:"name"`
	} `json:"categories"`
}

type releaseItem struct {
	GUID       string   `json:"guid"`
	IndexerID  int      `json:"indexer_id"`
	Indexer    string   `json:"indexer"`
	Title      string   `json:"title"`
	SizeGB     float64  `json:"size_gb"`
	AgeDays    int      `json:"age_days"`
	Seeders    *int     `json:"seeders,omitempty"`
	Leechers   *int     `json:"leechers,omitempty"`
	Grabs      *int     `json:"grabs,omitempty"`
	Protocol   string   `json:"protocol"`
	Categories []string `json:"categories,omitempty"`
}

func (p *prowlarr) search(ctx context.Context, a searchArgs) (any, error) {
	query := url.Values{"query": {a.Term}, "type": {a.Type}}
	for _, c := range a.Categories {
		query.Add("categories", strconv.Itoa(c))
	}
	for _, id := range a.IndexerIDs {
		query.Add("indexerIds", strconv.Itoa(id))
	}
	var releases []apiRelease
	if err := p.c.Get(ctx, "/search", query, &releases); err != nil {
		return nil, err
	}

	seeders := func(r apiRelease) int {
		if r.Seeders == nil {
			return -1
		}
		return *r.Seeders
	}
	slices.SortStableFunc(releases, func(x, y apiRelease) int {
		switch a.Sort {
		case "size":
			return cmp.Compare(y.Size, x.Size)
		case "age":
			return cmp.Compare(x.AgeHours, y.AgeHours)
		}
		return cmp.Compare(seeders(y), seeders(x))
	})

	items := make([]releaseItem, 0, len(releases))
	for _, r := range releases {
		it := releaseItem{
			GUID:      r.GUID,
			IndexerID: r.IndexerID,
			Indexer:   r.Indexer,
			Title:     r.Title,
			SizeGB:    arr.GB(r.Size),
			AgeDays:   r.Age,
			Seeders:   r.Seeders,
			Leechers:  r.Leechers,
			Grabs:     r.Grabs,
			Protocol:  r.Protocol,
		}
		for _, c := range r.Categories {
			if c.Name != "" && len(it.Categories) < 3 && !slices.Contains(it.Categories, c.Name) {
				it.Categories = append(it.Categories, c.Name)
			}
		}
		items = append(items, it)
	}
	return arr.Paginate(items, a.Offset, a.Limit), nil
}
