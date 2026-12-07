package lidarr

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
	MBID            string   `json:"mbid" required:"true" help:"MusicBrainz artist id from query lidarr lookup (artist_mbid for album results)"`
	QualityProfile  string   `json:"quality_profile" help:"profile name from query lidarr options; default: the root folder's default"`
	MetadataProfile string   `json:"metadata_profile" help:"which release types to track, from query lidarr options; default: the root folder's default"`
	RootFolder      string   `json:"root_folder" help:"root folder path from query lidarr options; default: the first folder"`
	Monitor         string   `json:"monitor" enum:"all,future,missing,existing,first,latest,none" default:"all" help:"which albums to monitor; none adds the artist without downloading anything"`
	Tags            []string `json:"tags" help:"existing tag labels from query lidarr options"`
	Search          bool     `json:"search" default:"true" help:"search for the monitored albums right after adding"`
}

type addResult struct {
	Added           artistItem `json:"added"`
	Path            string     `json:"path"`
	QualityProfile  string     `json:"quality_profile"`
	MetadataProfile string     `json:"metadata_profile"`
	Monitor         string     `json:"monitor"`
	Searching       bool       `json:"searching"`
	Next            string     `json:"next"`
}

func (l *lidarr) add(ctx context.Context, a addArgs) (any, error) {
	var existing []apiArtist
	if err := l.c.Get(ctx, "/artist", url.Values{"mbId": {a.MBID}}, &existing); err != nil {
		return nil, err
	}
	if i := slices.IndexFunc(existing, func(x apiArtist) bool { return x.ForeignArtistID == a.MBID }); i >= 0 {
		return nil, fmt.Errorf("%s is already in the library with id %d. Use query lidarr albums to see their albums, or do lidarr monitor and search to download some", existing[i].ArtistName, existing[i].ID)
	}

	// The lookup result is the artist resource Lidarr expects when adding.
	var results []map[string]any
	if err := l.c.Get(ctx, "/artist/lookup", url.Values{"term": {"lidarr:" + a.MBID}}, &results); err != nil {
		return nil, err
	}
	i := slices.IndexFunc(results, func(r map[string]any) bool { return r["foreignArtistId"] == a.MBID })
	if i < 0 {
		return nil, fmt.Errorf("no artist found with mbid %q. Find the right id with query lidarr lookup", a.MBID)
	}
	artist := results[i]

	folders, err := l.c.RootFolders(ctx)
	if err != nil {
		return nil, err
	}
	folder, err := arr.ResolveRootFolder(folders, a.RootFolder)
	if err != nil {
		return nil, err
	}
	profiles, err := l.c.Profiles(ctx, "/qualityprofile")
	if err != nil {
		return nil, err
	}
	profile, err := arr.ResolveProfile(profiles, a.QualityProfile, folder.DefaultQualityProfileID, "quality_profile")
	if err != nil {
		return nil, err
	}
	metadataProfiles, err := l.c.Profiles(ctx, "/metadataprofile")
	if err != nil {
		return nil, err
	}
	metadata, err := arr.ResolveProfile(metadataProfiles, a.MetadataProfile, folder.DefaultMetadataProfileID, "metadata_profile")
	if err != nil {
		return nil, err
	}
	tagIDs, err := l.c.ResolveTags(ctx, a.Tags)
	if err != nil {
		return nil, err
	}

	monitored := a.Monitor != "none"
	delete(artist, "id")
	artist["qualityProfileId"] = profile.ID
	artist["metadataProfileId"] = metadata.ID
	artist["rootFolderPath"] = folder.Path
	artist["monitored"] = monitored
	artist["tags"] = tagIDs
	artist["addOptions"] = map[string]any{
		"monitor":                a.Monitor,
		"monitored":              monitored,
		"searchForMissingAlbums": a.Search && monitored,
	}

	var added apiArtist
	if err := l.c.Post(ctx, "/artist", nil, artist, &added); err != nil {
		return nil, err
	}
	return addResult{
		Added:           toArtistItem(&added),
		Path:            added.Path,
		QualityProfile:  profile.Name,
		MetadataProfile: metadata.Name,
		Monitor:         a.Monitor,
		Searching:       a.Search && monitored,
		Next:            "Lidarr loads the albums in the background. List them with query lidarr albums in a minute",
	}, nil
}

type removeArgs struct {
	ID          int  `json:"id" required:"true" help:"artist library id"`
	DeleteFiles bool `json:"delete_files" default:"false" help:"also delete the artist files from disk. Only when the user explicitly asks"`
	Exclude     bool `json:"exclude" default:"false" help:"prevent import lists from adding the artist again"`
}

func (l *lidarr) remove(ctx context.Context, a removeArgs) (any, error) {
	ar, err := l.artistByID(ctx, a.ID)
	if err != nil {
		return nil, err
	}
	query := url.Values{
		"deleteFiles":            {strconv.FormatBool(a.DeleteFiles)},
		"addImportListExclusion": {strconv.FormatBool(a.Exclude)},
	}
	if err := l.c.Delete(ctx, fmt.Sprintf("/artist/%d", a.ID), query); err != nil {
		return nil, err
	}
	return map[string]any{
		"removed":       toArtistItem(ar),
		"files_deleted": a.DeleteFiles,
		"excluded":      a.Exclude,
	}, nil
}

type searchArgs struct {
	ID       int   `json:"id" help:"artist library id: searches all their monitored albums"`
	AlbumIDs []int `json:"album_ids" help:"album ids from query lidarr albums or wanted, instead of id"`
}

func (l *lidarr) search(ctx context.Context, a searchArgs) (any, error) {
	if (a.ID == 0) == (len(a.AlbumIDs) == 0) {
		return nil, &registry.ArgsError{Msg: `pass either "id" or "album_ids"`}
	}
	body := map[string]any{"name": "AlbumSearch", "albumIds": a.AlbumIDs}
	if a.ID != 0 {
		if _, err := l.artistByID(ctx, a.ID); err != nil {
			return nil, err
		}
		body = map[string]any{"name": "ArtistSearch", "artistId": a.ID}
	}
	cmd, err := l.c.Command(ctx, body)
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"command_id": cmd.ID,
		"status":     cmd.Status,
		"next":       "check progress with query lidarr queue in a minute",
	}, nil
}

type monitorArgs struct {
	ID        int   `json:"id" help:"artist library id. Unmonitored artists get no new albums"`
	AlbumIDs  []int `json:"album_ids" help:"album ids from query lidarr albums, instead of id"`
	Monitored bool  `json:"monitored" required:"true"`
}

func (l *lidarr) monitor(ctx context.Context, a monitorArgs) (any, error) {
	if (a.ID == 0) == (len(a.AlbumIDs) == 0) {
		return nil, &registry.ArgsError{Msg: `pass either "id" or "album_ids"`}
	}
	if len(a.AlbumIDs) > 0 {
		body := map[string]any{"albumIds": a.AlbumIDs, "monitored": a.Monitored}
		if err := l.c.Put(ctx, "/album/monitor", nil, body, nil); err != nil {
			return nil, err
		}
		return map[string]any{"album_ids": a.AlbumIDs, "monitored": a.Monitored}, nil
	}

	// Update the full resource so no other field changes.
	var artist map[string]any
	path := fmt.Sprintf("/artist/%d", a.ID)
	if err := l.c.Get(ctx, path, nil, &artist); err != nil {
		if arr.IsNotFound(err) {
			return nil, notFound(a.ID)
		}
		return nil, err
	}
	artist["monitored"] = a.Monitored
	var updated apiArtist
	if err := l.c.Put(ctx, path, nil, artist, &updated); err != nil {
		return nil, err
	}
	return toArtistItem(&updated), nil
}
