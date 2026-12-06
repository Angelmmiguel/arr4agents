package radarr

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

type statusResult struct {
	Version string   `json:"version"`
	Health  []string `json:"health"`
}

func (r *radarr) status(ctx context.Context, _ struct{}) (any, error) {
	var st struct {
		Version string `json:"version"`
	}
	if err := r.c.Get(ctx, "/system/status", nil, &st); err != nil {
		return nil, err
	}
	var health []apiHealth
	if err := r.c.Get(ctx, "/health", nil, &health); err != nil {
		return nil, err
	}
	res := statusResult{Version: st.Version, Health: []string{}}
	for _, h := range health {
		res.Health = append(res.Health, h.Type+": "+h.Message)
	}
	return res, nil
}

type lookupArgs struct {
	Term  string `json:"term" required:"true" help:"movie title. Also accepts tmdb:<id> or imdb:<tt id>"`
	Limit int    `json:"limit" default:"10"`
}

func (r *radarr) lookup(ctx context.Context, a lookupArgs) (any, error) {
	var movies []apiMovie
	if err := r.c.Get(ctx, "/movie/lookup", url.Values{"term": {a.Term}}, &movies); err != nil {
		return nil, err
	}
	items := make([]lookupItem, 0, len(movies))
	for _, m := range movies {
		genres := m.Genres
		if len(genres) > 3 {
			genres = genres[:3]
		}
		items = append(items, lookupItem{
			Title:     m.Title,
			Year:      m.Year,
			TMDBID:    m.TMDBID,
			IMDBID:    m.IMDBID,
			InLibrary: m.ID > 0,
			ID:        m.ID,
			Status:    m.Status,
			Runtime:   m.Runtime,
			Genres:    genres,
			Overview:  arr.Truncate(m.Overview, 160),
		})
	}
	return arr.Paginate(items, 0, a.Limit), nil
}

type libraryArgs struct {
	Filter string `json:"filter" help:"text the title must contain, case-insensitive"`
	Status string `json:"status" enum:"all,missing,downloaded,unmonitored,upcoming" default:"all" help:"missing: monitored and released but without file; upcoming: not released yet"`
	Sort   string `json:"sort" enum:"title,added,year,size" default:"title" help:"added, year and size sort newest/largest first"`
	Limit  int    `json:"limit" default:"20"`
	Offset int    `json:"offset" default:"0"`
}

func (r *radarr) library(ctx context.Context, a libraryArgs) (any, error) {
	var movies []apiMovie
	if err := r.c.Get(ctx, "/movie", nil, &movies); err != nil {
		return nil, err
	}

	filter := strings.ToLower(a.Filter)
	var selected []apiMovie
	for _, m := range movies {
		if filter != "" && !strings.Contains(strings.ToLower(m.Title), filter) {
			continue
		}
		keep := true
		switch a.Status {
		case "missing":
			keep = m.Monitored && m.IsAvailable && !m.hasFile()
		case "downloaded":
			keep = m.hasFile()
		case "unmonitored":
			keep = !m.Monitored
		case "upcoming":
			keep = !m.IsAvailable
		}
		if keep {
			selected = append(selected, m)
		}
	}

	slices.SortStableFunc(selected, func(x, y apiMovie) int {
		switch a.Sort {
		case "added":
			return cmp.Compare(y.Added, x.Added)
		case "year":
			return cmp.Compare(y.Year, x.Year)
		case "size":
			return cmp.Compare(y.size(), x.size())
		}
		return cmp.Compare(strings.ToLower(cmp.Or(x.SortTitle, x.Title)), strings.ToLower(cmp.Or(y.SortTitle, y.Title)))
	})

	items := make([]movieItem, len(selected))
	for i := range selected {
		items[i] = toMovieItem(&selected[i])
	}
	return arr.Paginate(items, a.Offset, a.Limit), nil
}

type movieArgs struct {
	ID     int `json:"id" help:"library id, from library or lookup"`
	TMDBID int `json:"tmdb_id" help:"alternative to id"`
}

func (r *radarr) movie(ctx context.Context, a movieArgs) (any, error) {
	if (a.ID == 0) == (a.TMDBID == 0) {
		return nil, &registry.ArgsError{Msg: `pass either "id" or "tmdb_id"`}
	}

	var m *apiMovie
	if a.ID != 0 {
		var err error
		if m, err = r.movieByID(ctx, a.ID); err != nil {
			return nil, err
		}
	} else {
		var found []apiMovie
		if err := r.c.Get(ctx, "/movie", url.Values{"tmdbId": {strconv.Itoa(a.TMDBID)}}, &found); err != nil {
			return nil, err
		}
		if len(found) == 0 {
			return nil, &notInLibraryError{tmdbID: a.TMDBID}
		}
		m = &found[0]
	}

	d := movieDetail{
		ID:                  m.ID,
		Title:               m.Title,
		Year:                m.Year,
		TMDBID:              m.TMDBID,
		IMDBID:              m.IMDBID,
		Status:              m.Status,
		Monitored:           m.Monitored,
		Available:           m.IsAvailable,
		HasFile:             m.hasFile(),
		MinimumAvailability: m.MinimumAvailability,
		Path:                m.Path,
		SizeGB:              arr.GB(m.size()),
		Genres:              m.Genres,
		Runtime:             m.Runtime,
		InCinemas:           date(m.InCinemas),
		DigitalRelease:      date(m.DigitalRelease),
		PhysicalRelease:     date(m.PhysicalRelease),
		Added:               date(m.Added),
		Overview:            arr.Truncate(m.Overview, 400),
	}
	if m.Ratings.IMDB.Value > 0 || m.Ratings.TMDB.Value > 0 {
		d.Ratings = &ratings{IMDB: m.Ratings.IMDB.Value, TMDB: m.Ratings.TMDB.Value}
	}
	if m.MovieFile != nil {
		d.File = &fileInfo{
			RelativePath: m.MovieFile.RelativePath,
			Quality:      m.fileQuality(),
			SizeGB:       arr.GB(m.MovieFile.Size),
		}
	}

	profiles, err := r.profiles(ctx)
	if err != nil {
		return nil, err
	}
	for _, p := range profiles {
		if p.ID == m.QualityProfileID {
			d.QualityProfile = p.Name
		}
	}
	if len(m.Tags) > 0 {
		tags, err := r.tags(ctx)
		if err != nil {
			return nil, err
		}
		for _, t := range tags {
			if slices.Contains(m.Tags, t.ID) {
				d.Tags = append(d.Tags, t.Label)
			}
		}
	}

	queue, err := r.queueRows(ctx)
	if err != nil {
		return nil, err
	}
	for _, q := range queue {
		if q.MovieID == m.ID {
			d.Queue = append(d.Queue, q)
		}
	}
	return d, nil
}

type notInLibraryError struct{ tmdbID int }

func (e *notInLibraryError) Error() string {
	return "movie with tmdb_id " + strconv.Itoa(e.tmdbID) + " is not in the library. Add it with do radarr add"
}

type pageArgs struct {
	Limit  int `json:"limit" default:"20"`
	Offset int `json:"offset" default:"0"`
}

func (r *radarr) queue(ctx context.Context, a pageArgs) (any, error) {
	rows, err := r.queueRows(ctx)
	if err != nil {
		return nil, err
	}
	return arr.Paginate(rows, a.Offset, a.Limit), nil
}

func (r *radarr) queueRows(ctx context.Context) ([]queueRow, error) {
	var q apiQueue
	query := url.Values{"page": {"1"}, "pageSize": {"500"}, "includeMovie": {"true"}}
	if err := r.c.Get(ctx, "/queue", query, &q); err != nil {
		return nil, err
	}
	rows := make([]queueRow, 0, len(q.Records))
	for _, rec := range q.Records {
		row := queueRow{
			MovieID:        rec.MovieID,
			Release:        rec.Title,
			Status:         rec.Status,
			State:          rec.TrackedDownloadState,
			Health:         rec.TrackedDownloadStatus,
			SizeGB:         arr.GB(int64(rec.Size)),
			TimeLeft:       rec.TimeLeft,
			ETA:            rec.EstimatedCompletionTime,
			Quality:        rec.Quality.Quality.Name,
			DownloadClient: rec.DownloadClient,
			Indexer:        rec.Indexer,
			Protocol:       rec.Protocol,
		}
		if rec.Movie != nil {
			row.Movie = rec.Movie.Title
			if rec.Movie.Year > 0 {
				row.Movie += " (" + strconv.Itoa(rec.Movie.Year) + ")"
			}
		}
		if rec.Size > 0 {
			row.Progress = int((rec.Size - rec.SizeLeft) * 100 / rec.Size)
		}
		if rec.ErrorMessage != "" {
			row.Messages = append(row.Messages, rec.ErrorMessage)
		}
		for _, sm := range rec.StatusMessages {
			for _, msg := range sm.Messages {
				if len(row.Messages) < 3 {
					row.Messages = append(row.Messages, msg)
				}
			}
		}
		rows = append(rows, row)
	}
	return rows, nil
}

type calendarArgs struct {
	Start       string `json:"start" help:"first day, YYYY-MM-DD; default today"`
	Days        int    `json:"days" default:"30" help:"number of days, up to 365"`
	Unmonitored bool   `json:"unmonitored" default:"false" help:"include unmonitored movies"`
}

func (r *radarr) calendar(ctx context.Context, a calendarArgs) (any, error) {
	start := now().UTC().Truncate(24 * time.Hour)
	if a.Start != "" {
		var err error
		if start, err = time.Parse(time.DateOnly, a.Start); err != nil {
			return nil, &registry.ArgsError{Msg: `arg "start" must be a date like 2026-01-31`}
		}
	}
	days := min(max(a.Days, 1), 365)
	end := start.AddDate(0, 0, days)

	var movies []apiMovie
	query := url.Values{
		"start":       {start.Format(time.DateOnly)},
		"end":         {end.Format(time.DateOnly)},
		"unmonitored": {strconv.FormatBool(a.Unmonitored)},
	}
	if err := r.c.Get(ctx, "/calendar", query, &movies); err != nil {
		return nil, err
	}

	items := make([]calendarItem, 0, len(movies))
	for _, m := range movies {
		items = append(items, calendarItem{
			ID:              m.ID,
			Title:           m.Title,
			Year:            m.Year,
			Monitored:       m.Monitored,
			HasFile:         m.hasFile(),
			InCinemas:       date(m.InCinemas),
			DigitalRelease:  date(m.DigitalRelease),
			PhysicalRelease: date(m.PhysicalRelease),
		})
	}
	first := func(c calendarItem) string {
		var dates []string
		for _, d := range []string{c.InCinemas, c.DigitalRelease, c.PhysicalRelease} {
			if d >= start.Format(time.DateOnly) {
				dates = append(dates, d)
			}
		}
		if len(dates) == 0 {
			return "9999"
		}
		return slices.Min(dates)
	}
	slices.SortStableFunc(items, func(x, y calendarItem) int { return cmp.Compare(first(x), first(y)) })
	return map[string]any{
		"start": start.Format(time.DateOnly),
		"end":   end.Format(time.DateOnly),
		"items": items,
	}, nil
}

type rootFolder struct {
	Path   string  `json:"path"`
	FreeGB float64 `json:"free_gb"`
}

type optionsResult struct {
	QualityProfiles     []string     `json:"quality_profiles"`
	RootFolders         []rootFolder `json:"root_folders"`
	Tags                []string     `json:"tags"`
	MinimumAvailability []string     `json:"minimum_availability"`
}

func (r *radarr) options(ctx context.Context, _ struct{}) (any, error) {
	profiles, err := r.profiles(ctx)
	if err != nil {
		return nil, err
	}
	var folders []apiRootFolder
	if err := r.c.Get(ctx, "/rootfolder", nil, &folders); err != nil {
		return nil, err
	}
	tags, err := r.tags(ctx)
	if err != nil {
		return nil, err
	}

	res := optionsResult{
		QualityProfiles:     []string{},
		RootFolders:         []rootFolder{},
		Tags:                []string{},
		MinimumAvailability: availability,
	}
	for _, p := range profiles {
		res.QualityProfiles = append(res.QualityProfiles, p.Name)
	}
	for _, f := range folders {
		res.RootFolders = append(res.RootFolders, rootFolder{Path: f.Path, FreeGB: arr.GB(f.FreeSpace)})
	}
	for _, t := range tags {
		res.Tags = append(res.Tags, t.Label)
	}
	return res, nil
}

var availability = []string{"announced", "inCinemas", "released"}
