package lidarr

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

func (l *lidarr) status(ctx context.Context, _ struct{}) (any, error) {
	return l.c.Status(ctx)
}

type lookupArgs struct {
	Term  string `json:"term" required:"true" help:"artist or album name"`
	Type  string `json:"type" enum:"artist,album" default:"artist" help:"album also returns the artist of each album, which is what add needs"`
	Limit int    `json:"limit" default:"10"`
}

func (l *lidarr) lookup(ctx context.Context, a lookupArgs) (any, error) {
	query := url.Values{"term": {a.Term}}
	if a.Type == "album" {
		var albums []apiAlbum
		if err := l.c.Get(ctx, "/album/lookup", query, &albums); err != nil {
			return nil, err
		}
		items := make([]albumLookupItem, 0, len(albums))
		for _, al := range albums {
			it := albumLookupItem{
				Title:       al.Title,
				MBID:        al.ForeignAlbumID,
				Type:        al.AlbumType,
				ReleaseDate: arr.Date(al.ReleaseDate),
				InLibrary:   al.ID > 0,
				ID:          al.ID,
			}
			if al.Artist != nil {
				it.Artist, it.ArtistMBID = al.Artist.ArtistName, al.Artist.ForeignArtistID
			}
			items = append(items, it)
		}
		return arr.Paginate(items, 0, a.Limit), nil
	}

	var artists []apiArtist
	if err := l.c.Get(ctx, "/artist/lookup", query, &artists); err != nil {
		return nil, err
	}
	items := make([]artistLookupItem, 0, len(artists))
	for _, ar := range artists {
		genres := ar.Genres
		if len(genres) > 3 {
			genres = genres[:3]
		}
		items = append(items, artistLookupItem{
			Name:           ar.ArtistName,
			MBID:           ar.ForeignArtistID,
			Disambiguation: ar.Disambiguation,
			Type:           ar.ArtistType,
			InLibrary:      ar.ID > 0,
			ID:             ar.ID,
			Genres:         genres,
			Overview:       arr.Truncate(ar.Overview, 160),
		})
	}
	return arr.Paginate(items, 0, a.Limit), nil
}

type libraryArgs struct {
	Filter string `json:"filter" help:"text the name must contain, case-insensitive"`
	Status string `json:"status" enum:"all,missing,unmonitored" default:"all" help:"missing: monitored with tracks of monitored albums not downloaded"`
	Sort   string `json:"sort" enum:"name,added,size" default:"name" help:"added and size sort newest/largest first"`
	Limit  int    `json:"limit" default:"20"`
	Offset int    `json:"offset" default:"0"`
}

func (l *lidarr) library(ctx context.Context, a libraryArgs) (any, error) {
	var all []apiArtist
	if err := l.c.Get(ctx, "/artist", nil, &all); err != nil {
		return nil, err
	}

	filter := strings.ToLower(a.Filter)
	var selected []apiArtist
	for _, ar := range all {
		if filter != "" && !strings.Contains(strings.ToLower(ar.ArtistName), filter) {
			continue
		}
		keep := true
		switch a.Status {
		case "missing":
			keep = ar.missing()
		case "unmonitored":
			keep = !ar.Monitored
		}
		if keep {
			selected = append(selected, ar)
		}
	}

	size := func(ar *apiArtist) int64 { _, _, _, _, s := ar.counts(); return s }
	slices.SortStableFunc(selected, func(x, y apiArtist) int {
		switch a.Sort {
		case "added":
			return cmp.Compare(y.Added, x.Added)
		case "size":
			return cmp.Compare(size(&y), size(&x))
		}
		return cmp.Compare(strings.ToLower(cmp.Or(x.SortName, x.ArtistName)), strings.ToLower(cmp.Or(y.SortName, y.ArtistName)))
	})

	items := make([]artistItem, len(selected))
	for i := range selected {
		items[i] = toArtistItem(&selected[i])
	}
	return arr.Paginate(items, a.Offset, a.Limit), nil
}

type artistArgs struct {
	ID   int    `json:"id" help:"library id, from library or lookup"`
	MBID string `json:"mbid" help:"MusicBrainz artist id, alternative to id"`
}

func (l *lidarr) artist(ctx context.Context, a artistArgs) (any, error) {
	if (a.ID == 0) == (a.MBID == "") {
		return nil, &registry.ArgsError{Msg: `pass either "id" or "mbid"`}
	}

	var ar *apiArtist
	if a.ID != 0 {
		var err error
		if ar, err = l.artistByID(ctx, a.ID); err != nil {
			return nil, err
		}
	} else {
		var found []apiArtist
		if err := l.c.Get(ctx, "/artist", url.Values{"mbId": {a.MBID}}, &found); err != nil {
			return nil, err
		}
		i := slices.IndexFunc(found, func(x apiArtist) bool { return x.ForeignArtistID == a.MBID })
		if i < 0 {
			return nil, &notInLibraryError{mbid: a.MBID}
		}
		ar = &found[i]
	}

	d := artistDetail{
		artistItem:     toArtistItem(ar),
		Disambiguation: ar.Disambiguation,
		Path:           ar.Path,
		Genres:         ar.Genres,
		Added:          arr.Date(ar.Added),
		Overview:       arr.Truncate(ar.Overview, 400),
	}
	profiles, err := l.c.Profiles(ctx, "/qualityprofile")
	if err != nil {
		return nil, err
	}
	d.QualityProfile = arr.ProfileName(profiles, ar.QualityProfileID)
	metadata, err := l.c.Profiles(ctx, "/metadataprofile")
	if err != nil {
		return nil, err
	}
	d.MetadataProfile = arr.ProfileName(metadata, ar.MetadataProfileID)
	if d.Tags, err = l.c.TagLabels(ctx, ar.Tags); err != nil {
		return nil, err
	}

	queue, err := l.queueRows(ctx)
	if err != nil {
		return nil, err
	}
	for _, q := range queue {
		if q.ArtistID == ar.ID {
			d.Queue = append(d.Queue, q)
		}
	}
	return d, nil
}

type notInLibraryError struct{ mbid string }

func (e *notInLibraryError) Error() string {
	return "artist with mbid " + e.mbid + " is not in the library. Add it with do lidarr add"
}

type albumsArgs struct {
	ID     int    `json:"id" required:"true" help:"artist library id"`
	Status string `json:"status" enum:"all,missing,downloaded,unmonitored" default:"all" help:"missing: monitored, released and not fully downloaded"`
	Limit  int    `json:"limit" default:"50"`
	Offset int    `json:"offset" default:"0"`
}

func (l *lidarr) albums(ctx context.Context, a albumsArgs) (any, error) {
	ar, err := l.artistByID(ctx, a.ID)
	if err != nil {
		return nil, err
	}
	var albums []apiAlbum
	if err := l.c.Get(ctx, "/album", url.Values{"artistId": {strconv.Itoa(a.ID)}}, &albums); err != nil {
		return nil, err
	}

	today := now().UTC().Format(time.RFC3339)
	items := []albumItem{}
	for i := range albums {
		al := &albums[i]
		files, wanted, _, _ := al.counts()
		keep := true
		switch a.Status {
		case "missing":
			keep = al.Monitored && files < wanted && al.ReleaseDate != "" && al.ReleaseDate <= today
		case "downloaded":
			keep = files > 0 && files >= wanted
		case "unmonitored":
			keep = !al.Monitored
		}
		if keep {
			it := toAlbumItem(al)
			it.Artist = ar.ArtistName
			items = append(items, it)
		}
	}
	slices.SortStableFunc(items, func(x, y albumItem) int { return cmp.Compare(y.ReleaseDate, x.ReleaseDate) })
	return arr.Paginate(items, a.Offset, a.Limit), nil
}

type pageArgs struct {
	Limit  int `json:"limit" default:"20"`
	Offset int `json:"offset" default:"0"`
}

func (l *lidarr) wanted(ctx context.Context, a pageArgs) (any, error) {
	limit := min(max(a.Limit, 1), arr.MaxLimit)
	offset := max(a.Offset, 0)
	var res struct {
		TotalRecords int        `json:"totalRecords"`
		Records      []apiAlbum `json:"records"`
	}
	// Lidarr pages by page number: fetch everything up to the requested
	// page in one request and slice it.
	query := url.Values{
		"page":          {"1"},
		"pageSize":      {strconv.Itoa(offset + limit)},
		"includeArtist": {"true"},
		"monitored":     {"true"},
		"sortKey":       {"releaseDate"},
		"sortDirection": {"descending"},
	}
	if err := l.c.Get(ctx, "/wanted/missing", query, &res); err != nil {
		return nil, err
	}
	items := make([]albumItem, 0, len(res.Records))
	for i := range res.Records {
		items = append(items, toAlbumItem(&res.Records[i]))
	}
	page := arr.Paginate(items, offset, limit)
	page.Total = res.TotalRecords
	if offset+len(page.Items) < res.TotalRecords {
		page.NextOffset = offset + len(page.Items)
	}
	return page, nil
}

func (l *lidarr) queue(ctx context.Context, a pageArgs) (any, error) {
	rows, err := l.queueRows(ctx)
	if err != nil {
		return nil, err
	}
	return arr.Paginate(rows, a.Offset, a.Limit), nil
}

func (l *lidarr) queueRows(ctx context.Context) ([]queueRow, error) {
	var q apiQueue
	if err := l.c.Queue(ctx, map[string]string{"includeArtist": "true", "includeAlbum": "true"}, &q); err != nil {
		return nil, err
	}
	rows := make([]queueRow, 0, len(q.Records))
	for _, rec := range q.Records {
		row := queueRow{ArtistID: rec.ArtistID, AlbumID: rec.AlbumID, QueueItem: rec.Item()}
		if rec.Artist != nil {
			row.Artist = rec.Artist.ArtistName
		}
		if rec.Album != nil {
			row.Album = rec.Album.Title
		}
		rows = append(rows, row)
	}
	return rows, nil
}

type calendarArgs struct {
	Start       string `json:"start" help:"first day, YYYY-MM-DD; default today"`
	Days        int    `json:"days" default:"30" help:"number of days, up to 365"`
	Unmonitored bool   `json:"unmonitored" default:"false" help:"include unmonitored albums"`
}

func (l *lidarr) calendar(ctx context.Context, a calendarArgs) (any, error) {
	start, end, err := arr.Window(a.Start, a.Days, 365, now())
	if err != nil {
		return nil, err
	}
	var albums []apiAlbum
	query := url.Values{
		"start":         {start.Format(time.DateOnly)},
		"end":           {end.Format(time.DateOnly)},
		"unmonitored":   {strconv.FormatBool(a.Unmonitored)},
		"includeArtist": {"true"},
	}
	if err := l.c.Get(ctx, "/calendar", query, &albums); err != nil {
		return nil, err
	}
	slices.SortStableFunc(albums, func(x, y apiAlbum) int { return cmp.Compare(x.ReleaseDate, y.ReleaseDate) })
	items := make([]albumItem, 0, len(albums))
	for i := range albums {
		items = append(items, toAlbumItem(&albums[i]))
	}
	return map[string]any{
		"start": start.Format(time.DateOnly),
		"end":   end.Format(time.DateOnly),
		"items": items,
	}, nil
}

type optionsResult struct {
	arr.Options
	MetadataProfiles []string `json:"metadata_profiles"`
	Monitor          []string `json:"monitor"`
}

func (l *lidarr) options(ctx context.Context, _ struct{}) (any, error) {
	opts, err := l.c.LoadOptions(ctx)
	if err != nil {
		return nil, err
	}
	metadata, err := l.c.Profiles(ctx, "/metadataprofile")
	if err != nil {
		return nil, err
	}
	res := optionsResult{Options: opts, MetadataProfiles: []string{}, Monitor: monitorOptions}
	for _, p := range metadata {
		res.MetadataProfiles = append(res.MetadataProfiles, p.Name)
	}
	return res, nil
}

var monitorOptions = []string{"all", "future", "missing", "existing", "first", "latest", "none"}
