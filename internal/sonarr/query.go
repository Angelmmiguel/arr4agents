package sonarr

import (
	"cmp"
	"context"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Angelmmiguel/arr4agents/internal/arr"
	"github.com/Angelmmiguel/arr4agents/internal/registry"
)

func (s *sonarr) status(ctx context.Context, _ struct{}) (any, error) {
	return s.c.Status(ctx)
}

type lookupArgs struct {
	Term  string `json:"term" required:"true" help:"series title. Also accepts tvdb:<id>"`
	Limit int    `json:"limit" default:"10"`
}

func (s *sonarr) lookup(ctx context.Context, a lookupArgs) (any, error) {
	var series []apiSeries
	if err := s.c.Get(ctx, "/series/lookup", url.Values{"term": {a.Term}}, &series); err != nil {
		return nil, err
	}
	items := make([]lookupItem, 0, len(series))
	for _, sr := range series {
		genres := sr.Genres
		if len(genres) > 3 {
			genres = genres[:3]
		}
		items = append(items, lookupItem{
			Title:     sr.Title,
			Year:      sr.Year,
			TVDBID:    sr.TVDBID,
			IMDBID:    sr.IMDBID,
			InLibrary: sr.ID > 0,
			ID:        sr.ID,
			Status:    sr.Status,
			Network:   sr.Network,
			Seasons:   countSeasons(sr.Seasons),
			Genres:    genres,
			Overview:  arr.Truncate(sr.Overview, 160),
		})
	}
	return arr.Paginate(items, 0, a.Limit), nil
}

// countSeasons counts regular seasons, without specials (season 0).
func countSeasons(seasons []apiSeason) int {
	n := 0
	for _, s := range seasons {
		if s.SeasonNumber > 0 {
			n++
		}
	}
	return n
}

type libraryArgs struct {
	Filter string `json:"filter" help:"text the title must contain, case-insensitive"`
	Status string `json:"status" enum:"all,missing,continuing,ended,unmonitored" default:"all" help:"missing: monitored with aired episodes not downloaded"`
	Sort   string `json:"sort" enum:"title,added,year,size" default:"title" help:"added, year and size sort newest/largest first"`
	Limit  int    `json:"limit" default:"20"`
	Offset int    `json:"offset" default:"0"`
}

func (s *sonarr) library(ctx context.Context, a libraryArgs) (any, error) {
	var all []apiSeries
	if err := s.c.Get(ctx, "/series", nil, &all); err != nil {
		return nil, err
	}

	filter := strings.ToLower(a.Filter)
	var selected []apiSeries
	for _, sr := range all {
		if filter != "" && !strings.Contains(strings.ToLower(sr.Title), filter) {
			continue
		}
		keep := true
		switch a.Status {
		case "missing":
			keep = sr.missing()
		case "continuing", "ended":
			keep = sr.Status == a.Status
		case "unmonitored":
			keep = !sr.Monitored
		}
		if keep {
			selected = append(selected, sr)
		}
	}

	slices.SortStableFunc(selected, func(x, y apiSeries) int {
		switch a.Sort {
		case "added":
			return cmp.Compare(y.Added, x.Added)
		case "year":
			return cmp.Compare(y.Year, x.Year)
		case "size":
			return cmp.Compare(y.stats().SizeOnDisk, x.stats().SizeOnDisk)
		}
		return cmp.Compare(strings.ToLower(cmp.Or(x.SortTitle, x.Title)), strings.ToLower(cmp.Or(y.SortTitle, y.Title)))
	})

	items := make([]seriesItem, len(selected))
	for i := range selected {
		items[i] = toSeriesItem(&selected[i])
	}
	return arr.Paginate(items, a.Offset, a.Limit), nil
}

type seriesArgs struct {
	ID     int `json:"id" help:"library id, from library or lookup"`
	TVDBID int `json:"tvdb_id" help:"alternative to id"`
}

func (s *sonarr) series(ctx context.Context, a seriesArgs) (any, error) {
	if (a.ID == 0) == (a.TVDBID == 0) {
		return nil, &registry.ArgsError{Msg: `pass either "id" or "tvdb_id"`}
	}

	var sr *apiSeries
	if a.ID != 0 {
		var err error
		if sr, err = s.seriesByID(ctx, a.ID); err != nil {
			return nil, err
		}
	} else {
		var found []apiSeries
		if err := s.c.Get(ctx, "/series", url.Values{"tvdbId": {strconv.Itoa(a.TVDBID)}}, &found); err != nil {
			return nil, err
		}
		if len(found) == 0 {
			return nil, &notInLibraryError{tvdbID: a.TVDBID}
		}
		sr = &found[0]
	}

	st := sr.stats()
	d := seriesDetail{
		ID:             sr.ID,
		Title:          sr.Title,
		Year:           sr.Year,
		TVDBID:         sr.TVDBID,
		IMDBID:         sr.IMDBID,
		Status:         sr.Status,
		Network:        sr.Network,
		Monitored:      sr.Monitored,
		SeriesType:     sr.SeriesType,
		Path:           sr.Path,
		Episodes:       episodes(st),
		Total:          st.TotalEpisodeCount,
		SizeGB:         arr.GB(st.SizeOnDisk),
		Seasons:        []seasonInfo{},
		Genres:         sr.Genres,
		Runtime:        sr.Runtime,
		FirstAired:     arr.Date(sr.FirstAired),
		PreviousAiring: arr.Date(sr.PreviousAiring),
		NextAiring:     arr.Date(sr.NextAiring),
		Added:          arr.Date(sr.Added),
		Overview:       arr.Truncate(sr.Overview, 400),
	}
	for _, season := range sr.Seasons {
		info := seasonInfo{Season: season.SeasonNumber, Monitored: season.Monitored, Episodes: "0/0"}
		if season.Statistics != nil {
			info.Episodes = episodes(*season.Statistics)
			info.Total = season.Statistics.TotalEpisodeCount
			info.SizeGB = arr.GB(season.Statistics.SizeOnDisk)
		}
		d.Seasons = append(d.Seasons, info)
	}

	profiles, err := s.c.Profiles(ctx, "/qualityprofile")
	if err != nil {
		return nil, err
	}
	d.QualityProfile = arr.ProfileName(profiles, sr.QualityProfileID)
	if d.Tags, err = s.c.TagLabels(ctx, sr.Tags); err != nil {
		return nil, err
	}

	queue, err := s.queueRows(ctx)
	if err != nil {
		return nil, err
	}
	for _, q := range queue {
		if q.SeriesID == sr.ID {
			d.Queue = append(d.Queue, q)
		}
	}
	return d, nil
}

type notInLibraryError struct{ tvdbID int }

func (e *notInLibraryError) Error() string {
	return "series with tvdb_id " + strconv.Itoa(e.tvdbID) + " is not in the library. Add it with do sonarr add"
}

type episodesArgs struct {
	ID      int    `json:"id" required:"true" help:"series library id"`
	Seasons []int  `json:"seasons" help:"season numbers; default: all seasons. Season 0 holds specials"`
	Status  string `json:"status" enum:"all,missing,downloaded,unmonitored" default:"all" help:"missing: monitored, aired and not downloaded"`
	Limit   int    `json:"limit" default:"50"`
	Offset  int    `json:"offset" default:"0"`
}

func (s *sonarr) episodes(ctx context.Context, a episodesArgs) (any, error) {
	var eps []apiEpisode
	query := url.Values{"seriesId": {strconv.Itoa(a.ID)}, "includeEpisodeFile": {"true"}}
	if err := s.c.Get(ctx, "/episode", query, &eps); err != nil {
		return nil, err
	}
	if len(eps) == 0 {
		// Sonarr returns an empty list for unknown series.
		if _, err := s.seriesByID(ctx, a.ID); err != nil {
			return nil, err
		}
	}

	today := now().UTC().Format(time.RFC3339)
	items := []episodeItem{}
	for i := range eps {
		e := &eps[i]
		if len(a.Seasons) > 0 && !slices.Contains(a.Seasons, e.SeasonNumber) {
			continue
		}
		keep := true
		switch a.Status {
		case "missing":
			keep = e.Monitored && !e.HasFile && e.AirDateUTC != "" && e.AirDateUTC <= today
		case "downloaded":
			keep = e.HasFile
		case "unmonitored":
			keep = !e.Monitored
		}
		if keep {
			items = append(items, toEpisodeItem(e))
		}
	}
	slices.SortStableFunc(items, func(x, y episodeItem) int { return cmp.Compare(x.Episode, y.Episode) })
	return arr.Paginate(items, a.Offset, a.Limit), nil
}

type pageArgs struct {
	Limit  int `json:"limit" default:"20"`
	Offset int `json:"offset" default:"0"`
}

func (s *sonarr) wanted(ctx context.Context, a pageArgs) (any, error) {
	limit := min(max(a.Limit, 1), arr.MaxLimit)
	offset := max(a.Offset, 0)
	var res struct {
		TotalRecords int          `json:"totalRecords"`
		Records      []apiEpisode `json:"records"`
	}
	// Sonarr pages by page number: fetch everything up to the requested
	// page in one request and slice it.
	query := url.Values{
		"page":          {"1"},
		"pageSize":      {strconv.Itoa(offset + limit)},
		"includeSeries": {"true"},
		"monitored":     {"true"},
		"sortKey":       {"episodes.airDateUtc"},
		"sortDirection": {"descending"},
	}
	if err := s.c.Get(ctx, "/wanted/missing", query, &res); err != nil {
		return nil, err
	}
	items := make([]seriesEpisode, 0, len(res.Records))
	for i := range res.Records {
		items = append(items, toSeriesEpisode(&res.Records[i]))
	}
	page := arr.Paginate(items, offset, limit)
	page.Total = res.TotalRecords
	if offset+len(page.Items) < res.TotalRecords {
		page.NextOffset = offset + len(page.Items)
	}
	return page, nil
}

func (s *sonarr) queue(ctx context.Context, a pageArgs) (any, error) {
	rows, err := s.queueRows(ctx)
	if err != nil {
		return nil, err
	}
	return arr.Paginate(rows, a.Offset, a.Limit), nil
}

func (s *sonarr) queueRows(ctx context.Context) ([]queueRow, error) {
	var q apiQueue
	if err := s.c.Queue(ctx, map[string]string{"includeSeries": "true", "includeEpisode": "true"}, &q); err != nil {
		return nil, err
	}
	rows := make([]queueRow, 0, len(q.Records))
	for _, rec := range q.Records {
		row := queueRow{SeriesID: rec.SeriesID, EpisodeID: rec.EpisodeID, QueueItem: rec.Item()}
		if rec.Series != nil {
			row.Series = arr.WithYear(rec.Series.Title, rec.Series.Year)
		}
		if ep := rec.Episode; ep != nil {
			e := apiEpisode{SeasonNumber: ep.SeasonNumber, EpisodeNumber: ep.EpisodeNumber}
			row.Episode = strings.TrimSpace(e.code() + " " + ep.Title)
		}
		rows = append(rows, row)
	}
	return rows, nil
}

type calendarArgs struct {
	Start       string `json:"start" help:"first day, YYYY-MM-DD; default today"`
	Days        int    `json:"days" default:"7" help:"number of days, up to 90"`
	Unmonitored bool   `json:"unmonitored" default:"false" help:"include unmonitored episodes"`
}

func (s *sonarr) calendar(ctx context.Context, a calendarArgs) (any, error) {
	start, end, err := arr.Window(a.Start, a.Days, 90, now())
	if err != nil {
		return nil, err
	}
	var eps []apiEpisode
	query := url.Values{
		"start":         {start.Format(time.DateOnly)},
		"end":           {end.Format(time.DateOnly)},
		"unmonitored":   {strconv.FormatBool(a.Unmonitored)},
		"includeSeries": {"true"},
	}
	if err := s.c.Get(ctx, "/calendar", query, &eps); err != nil {
		return nil, err
	}
	slices.SortStableFunc(eps, func(x, y apiEpisode) int { return cmp.Compare(x.AirDateUTC, y.AirDateUTC) })
	items := make([]seriesEpisode, 0, len(eps))
	for i := range eps {
		items = append(items, toSeriesEpisode(&eps[i]))
	}
	return map[string]any{
		"start": start.Format(time.DateOnly),
		"end":   end.Format(time.DateOnly),
		"items": items,
	}, nil
}

type optionsResult struct {
	arr.Options
	SeriesTypes []string `json:"series_types"`
	Monitor     []string `json:"monitor"`
}

func (s *sonarr) options(ctx context.Context, _ struct{}) (any, error) {
	opts, err := s.c.LoadOptions(ctx)
	if err != nil {
		return nil, err
	}
	return optionsResult{Options: opts, SeriesTypes: seriesTypes, Monitor: monitorOptions}, nil
}

var (
	seriesTypes    = []string{"standard", "daily", "anime"}
	monitorOptions = []string{"all", "future", "missing", "existing", "pilot", "firstSeason", "lastSeason", "none"}
)
