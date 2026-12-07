package radarr

import (
	"context"
	"fmt"
	"net/url"
	"strconv"

	"github.com/Angelmmiguel/arr4agents/internal/arr"
	"github.com/Angelmmiguel/arr4agents/internal/registry"
)

type addArgs struct {
	TMDBID              int      `json:"tmdb_id" required:"true" help:"from query radarr lookup"`
	QualityProfile      string   `json:"quality_profile" help:"profile name from query radarr options; default: the first profile"`
	RootFolder          string   `json:"root_folder" help:"root folder path from query radarr options; default: the first folder"`
	MinimumAvailability string   `json:"minimum_availability" enum:"announced,inCinemas,released" default:"released" help:"when the movie is considered available for download"`
	Monitored           bool     `json:"monitored" default:"true"`
	Tags                []string `json:"tags" help:"existing tag labels from query radarr options"`
	Search              bool     `json:"search" default:"true" help:"search for a download right after adding"`
}

type addResult struct {
	Added          movieItem `json:"added"`
	Path           string    `json:"path"`
	QualityProfile string    `json:"quality_profile"`
	Searching      bool      `json:"searching"`
}

func (r *radarr) add(ctx context.Context, a addArgs) (any, error) {
	var existing []apiMovie
	if err := r.c.Get(ctx, "/movie", url.Values{"tmdbId": {strconv.Itoa(a.TMDBID)}}, &existing); err != nil {
		return nil, err
	}
	if len(existing) > 0 {
		m := existing[0]
		return nil, fmt.Errorf("%s (%d) is already in the library with id %d. Use query radarr movie to inspect it or do radarr search to download it", m.Title, m.Year, m.ID)
	}

	// The lookup result is the movie resource Radarr expects when adding.
	var movie map[string]any
	if err := r.c.Get(ctx, "/movie/lookup/tmdb", url.Values{"tmdbId": {strconv.Itoa(a.TMDBID)}}, &movie); err != nil {
		if arr.IsNotFound(err) {
			return nil, fmt.Errorf("no movie found with tmdb_id %d. Find the right id with query radarr lookup", a.TMDBID)
		}
		return nil, err
	}
	if t, _ := movie["title"].(string); t == "" {
		return nil, fmt.Errorf("no movie found with tmdb_id %d. Find the right id with query radarr lookup", a.TMDBID)
	}

	profiles, err := r.c.Profiles(ctx, "/qualityprofile")
	if err != nil {
		return nil, err
	}
	profile, err := arr.ResolveProfile(profiles, a.QualityProfile, 0, "quality_profile")
	if err != nil {
		return nil, err
	}
	folders, err := r.c.RootFolders(ctx)
	if err != nil {
		return nil, err
	}
	folder, err := arr.ResolveRootFolder(folders, a.RootFolder)
	if err != nil {
		return nil, err
	}
	tagIDs, err := r.c.ResolveTags(ctx, a.Tags)
	if err != nil {
		return nil, err
	}

	delete(movie, "id")
	movie["qualityProfileId"] = profile.ID
	movie["rootFolderPath"] = folder.Path
	movie["monitored"] = a.Monitored
	movie["minimumAvailability"] = a.MinimumAvailability
	movie["tags"] = tagIDs
	monitor := "movieOnly"
	if !a.Monitored {
		monitor = "none"
	}
	movie["addOptions"] = map[string]any{"searchForMovie": a.Search, "monitor": monitor}

	var added apiMovie
	if err := r.c.Post(ctx, "/movie", nil, movie, &added); err != nil {
		return nil, err
	}
	return addResult{
		Added:          toMovieItem(&added),
		Path:           added.Path,
		QualityProfile: profile.Name,
		Searching:      a.Search,
	}, nil
}

type removeArgs struct {
	ID          int  `json:"id" required:"true" help:"library id"`
	DeleteFiles bool `json:"delete_files" default:"false" help:"also delete the movie files from disk. Only when the user explicitly asks"`
	Exclude     bool `json:"exclude" default:"false" help:"prevent lists from adding the movie again"`
}

func (r *radarr) remove(ctx context.Context, a removeArgs) (any, error) {
	m, err := r.movieByID(ctx, a.ID)
	if err != nil {
		return nil, err
	}
	query := url.Values{
		"deleteFiles":        {strconv.FormatBool(a.DeleteFiles)},
		"addImportExclusion": {strconv.FormatBool(a.Exclude)},
	}
	if err := r.c.Delete(ctx, fmt.Sprintf("/movie/%d", a.ID), query); err != nil {
		return nil, err
	}
	return map[string]any{
		"removed":       toMovieItem(m),
		"files_deleted": a.DeleteFiles,
		"excluded":      a.Exclude,
	}, nil
}

type searchArgs struct {
	IDs []int `json:"ids" required:"true" help:"library ids of the movies to search for"`
}

func (r *radarr) search(ctx context.Context, a searchArgs) (any, error) {
	if len(a.IDs) == 0 {
		return nil, &registry.ArgsError{Msg: `arg "ids" must contain at least one id`}
	}
	cmd, err := r.c.Command(ctx, map[string]any{"name": "MoviesSearch", "movieIds": a.IDs})
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"command_id": cmd.ID,
		"status":     cmd.Status,
		"movie_ids":  a.IDs,
		"next":       "check progress with query radarr queue in a minute",
	}, nil
}

type monitorArgs struct {
	ID        int  `json:"id" required:"true" help:"library id"`
	Monitored bool `json:"monitored" required:"true"`
}

func (r *radarr) monitor(ctx context.Context, a monitorArgs) (any, error) {
	// Update the full resource so no other field changes.
	var movie map[string]any
	path := fmt.Sprintf("/movie/%d", a.ID)
	if err := r.c.Get(ctx, path, nil, &movie); err != nil {
		if arr.IsNotFound(err) {
			return nil, fmt.Errorf("no movie with id %d in the library. Find ids with query radarr library", a.ID)
		}
		return nil, err
	}
	movie["monitored"] = a.Monitored
	var updated apiMovie
	if err := r.c.Put(ctx, path, nil, movie, &updated); err != nil {
		return nil, err
	}
	return toMovieItem(&updated), nil
}
