package sonarr

import (
	"context"
	"fmt"
	"net/url"
	"slices"
	"strconv"

	"github.com/Angelmmiguel/arr4agents/internal/arr"
	"github.com/Angelmmiguel/arr4agents/internal/registry"
)

type addArgs struct {
	TVDBID         int      `json:"tvdb_id" required:"true" help:"from query sonarr lookup"`
	QualityProfile string   `json:"quality_profile" help:"profile name from query sonarr options; default: the first profile"`
	RootFolder     string   `json:"root_folder" help:"root folder path from query sonarr options; default: the first folder"`
	Monitor        string   `json:"monitor" enum:"all,future,missing,existing,pilot,firstSeason,lastSeason,none" default:"all" help:"which episodes to monitor; future: only episodes not aired yet"`
	SeriesType     string   `json:"series_type" enum:"standard,daily,anime" default:"standard" help:"daily for talk shows and news, anime for absolute numbering"`
	SeasonFolder   bool     `json:"season_folder" default:"true" help:"put each season in its own folder"`
	Tags           []string `json:"tags" help:"existing tag labels from query sonarr options"`
	Search         bool     `json:"search" default:"true" help:"search for the monitored episodes right after adding"`
}

type addResult struct {
	Added          seriesItem `json:"added"`
	Path           string     `json:"path"`
	QualityProfile string     `json:"quality_profile"`
	Monitor        string     `json:"monitor"`
	Searching      bool       `json:"searching"`
}

func (s *sonarr) add(ctx context.Context, a addArgs) (any, error) {
	var existing []apiSeries
	if err := s.c.Get(ctx, "/series", url.Values{"tvdbId": {strconv.Itoa(a.TVDBID)}}, &existing); err != nil {
		return nil, err
	}
	if len(existing) > 0 {
		sr := existing[0]
		return nil, fmt.Errorf("%s is already in the library with id %d. Use query sonarr series to inspect it or do sonarr search to download it", arr.WithYear(sr.Title, sr.Year), sr.ID)
	}

	// The lookup result is the series resource Sonarr expects when adding.
	var results []map[string]any
	if err := s.c.Get(ctx, "/series/lookup", url.Values{"term": {"tvdb:" + strconv.Itoa(a.TVDBID)}}, &results); err != nil {
		return nil, err
	}
	i := slices.IndexFunc(results, func(r map[string]any) bool {
		id, _ := r["tvdbId"].(float64)
		return int(id) == a.TVDBID
	})
	if i < 0 {
		return nil, fmt.Errorf("no series found with tvdb_id %d. Find the right id with query sonarr lookup", a.TVDBID)
	}
	series := results[i]

	profiles, err := s.c.Profiles(ctx, "/qualityprofile")
	if err != nil {
		return nil, err
	}
	profile, err := arr.ResolveProfile(profiles, a.QualityProfile, 0, "quality_profile")
	if err != nil {
		return nil, err
	}
	folders, err := s.c.RootFolders(ctx)
	if err != nil {
		return nil, err
	}
	folder, err := arr.ResolveRootFolder(folders, a.RootFolder)
	if err != nil {
		return nil, err
	}
	tagIDs, err := s.c.ResolveTags(ctx, a.Tags)
	if err != nil {
		return nil, err
	}

	delete(series, "id")
	series["qualityProfileId"] = profile.ID
	series["rootFolderPath"] = folder.Path
	series["monitored"] = a.Monitor != "none"
	series["seriesType"] = a.SeriesType
	series["seasonFolder"] = a.SeasonFolder
	series["tags"] = tagIDs
	series["addOptions"] = map[string]any{
		"monitor":                      a.Monitor,
		"searchForMissingEpisodes":     a.Search,
		"searchForCutoffUnmetEpisodes": false,
	}
	// Sonarr v3 requires a language profile. v4 ignores it.
	var languages []arr.Profile
	if err := s.c.Get(ctx, "/languageprofile", nil, &languages); err == nil && len(languages) > 0 {
		series["languageProfileId"] = languages[0].ID
	}

	var added apiSeries
	if err := s.c.Post(ctx, "/series", nil, series, &added); err != nil {
		return nil, err
	}
	return addResult{
		Added:          toSeriesItem(&added),
		Path:           added.Path,
		QualityProfile: profile.Name,
		Monitor:        a.Monitor,
		Searching:      a.Search,
	}, nil
}

type removeArgs struct {
	ID          int  `json:"id" required:"true" help:"library id"`
	DeleteFiles bool `json:"delete_files" default:"false" help:"also delete the series files from disk. Only when the user explicitly asks"`
	Exclude     bool `json:"exclude" default:"false" help:"prevent import lists from adding the series again"`
}

func (s *sonarr) remove(ctx context.Context, a removeArgs) (any, error) {
	sr, err := s.seriesByID(ctx, a.ID)
	if err != nil {
		return nil, err
	}
	query := url.Values{
		"deleteFiles":            {strconv.FormatBool(a.DeleteFiles)},
		"addImportListExclusion": {strconv.FormatBool(a.Exclude)},
	}
	if err := s.c.Delete(ctx, fmt.Sprintf("/series/%d", a.ID), query); err != nil {
		return nil, err
	}
	return map[string]any{
		"removed":       toSeriesItem(sr),
		"files_deleted": a.DeleteFiles,
		"excluded":      a.Exclude,
	}, nil
}

type searchArgs struct {
	ID         int   `json:"id" help:"series library id. Searches the whole series unless seasons is set"`
	Seasons    []int `json:"seasons" help:"season numbers of the series to search"`
	EpisodeIDs []int `json:"episode_ids" help:"episode ids from query sonarr episodes or wanted, instead of id"`
}

func (s *sonarr) search(ctx context.Context, a searchArgs) (any, error) {
	if (a.ID == 0) == (len(a.EpisodeIDs) == 0) {
		return nil, &registry.ArgsError{Msg: `pass either "id" (optionally with "seasons") or "episode_ids"`}
	}
	var commands []map[string]any
	switch {
	case len(a.EpisodeIDs) > 0:
		commands = append(commands, map[string]any{"name": "EpisodeSearch", "episodeIds": a.EpisodeIDs})
	case len(a.Seasons) > 0:
		if _, err := s.seriesByID(ctx, a.ID); err != nil {
			return nil, err
		}
		for _, n := range a.Seasons {
			commands = append(commands, map[string]any{"name": "SeasonSearch", "seriesId": a.ID, "seasonNumber": n})
		}
	default:
		if _, err := s.seriesByID(ctx, a.ID); err != nil {
			return nil, err
		}
		commands = append(commands, map[string]any{"name": "SeriesSearch", "seriesId": a.ID})
	}

	ids := []int{}
	for _, body := range commands {
		cmd, err := s.c.Command(ctx, body)
		if err != nil {
			return nil, err
		}
		ids = append(ids, cmd.ID)
	}
	return map[string]any{
		"command_ids": ids,
		"next":        "check progress with query sonarr queue in a minute",
	}, nil
}

type monitorArgs struct {
	ID         int   `json:"id" help:"series library id. Changes the whole series unless seasons is set"`
	Seasons    []int `json:"seasons" help:"season numbers of the series to change, with all their episodes"`
	EpisodeIDs []int `json:"episode_ids" help:"episode ids from query sonarr episodes, instead of id"`
	Monitored  bool  `json:"monitored" required:"true"`
}

func (s *sonarr) monitor(ctx context.Context, a monitorArgs) (any, error) {
	if (a.ID == 0) == (len(a.EpisodeIDs) == 0) {
		return nil, &registry.ArgsError{Msg: `pass either "id" (optionally with "seasons") or "episode_ids"`}
	}
	if len(a.EpisodeIDs) > 0 {
		body := map[string]any{"episodeIds": a.EpisodeIDs, "monitored": a.Monitored}
		if err := s.c.Put(ctx, "/episode/monitor", nil, body, nil); err != nil {
			return nil, err
		}
		return map[string]any{"episode_ids": a.EpisodeIDs, "monitored": a.Monitored}, nil
	}

	// Update the full resource so no other field changes.
	var series map[string]any
	path := fmt.Sprintf("/series/%d", a.ID)
	if err := s.c.Get(ctx, path, nil, &series); err != nil {
		if arr.IsNotFound(err) {
			return nil, notFound(a.ID)
		}
		return nil, err
	}
	if len(a.Seasons) == 0 {
		series["monitored"] = a.Monitored
	} else {
		seasons, _ := series["seasons"].([]any)
		for _, n := range a.Seasons {
			found := false
			for _, raw := range seasons {
				season, _ := raw.(map[string]any)
				if num, _ := season["seasonNumber"].(float64); int(num) == n {
					season["monitored"] = a.Monitored
					found = true
				}
			}
			if !found {
				return nil, &registry.ArgsError{Msg: fmt.Sprintf("series %d has no season %d", a.ID, n)}
			}
		}
	}
	var updated apiSeries
	if err := s.c.Put(ctx, path, nil, series, &updated); err != nil {
		return nil, err
	}
	res := map[string]any{"series": toSeriesItem(&updated)}
	if len(a.Seasons) > 0 {
		res["seasons"] = a.Seasons
		res["monitored"] = a.Monitored
	}
	return res, nil
}
