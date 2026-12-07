package lidarr

import (
	"fmt"

	"github.com/Angelmmiguel/arr4agents/internal/arr"
)

// Upstream API types. Only the fields arr4agents uses are decoded.

type apiArtist struct {
	ID                int      `json:"id"`
	ArtistName        string   `json:"artistName"`
	SortName          string   `json:"sortName"`
	ForeignArtistID   string   `json:"foreignArtistId"`
	Status            string   `json:"status"`
	ArtistType        string   `json:"artistType"`
	Disambiguation    string   `json:"disambiguation"`
	Overview          string   `json:"overview"`
	Monitored         bool     `json:"monitored"`
	QualityProfileID  int      `json:"qualityProfileId"`
	MetadataProfileID int      `json:"metadataProfileId"`
	Path              string   `json:"path"`
	Genres            []string `json:"genres"`
	Tags              []int    `json:"tags"`
	Added             string   `json:"added"`
	Statistics        *struct {
		AlbumCount      int   `json:"albumCount"`
		TrackFileCount  int   `json:"trackFileCount"`
		TrackCount      int   `json:"trackCount"`
		TotalTrackCount int   `json:"totalTrackCount"`
		SizeOnDisk      int64 `json:"sizeOnDisk"`
	} `json:"statistics"`
}

func (a *apiArtist) counts() (albums, files, tracks, total int, size int64) {
	if s := a.Statistics; s != nil {
		return s.AlbumCount, s.TrackFileCount, s.TrackCount, s.TotalTrackCount, s.SizeOnDisk
	}
	return
}

// missing reports whether a monitored artist lacks tracks of monitored albums.
func (a *apiArtist) missing() bool {
	_, files, tracks, _, _ := a.counts()
	return a.Monitored && files < tracks
}

type apiAlbum struct {
	ID             int    `json:"id"`
	Title          string `json:"title"`
	Disambiguation string `json:"disambiguation"`
	ArtistID       int    `json:"artistId"`
	ForeignAlbumID string `json:"foreignAlbumId"`
	AlbumType      string `json:"albumType"`
	ReleaseDate    string `json:"releaseDate"`
	Monitored      bool   `json:"monitored"`
	Artist         *struct {
		ArtistName      string `json:"artistName"`
		ForeignArtistID string `json:"foreignArtistId"`
	} `json:"artist"`
	Statistics *struct {
		TrackFileCount  int   `json:"trackFileCount"`
		TrackCount      int   `json:"trackCount"`
		TotalTrackCount int   `json:"totalTrackCount"`
		SizeOnDisk      int64 `json:"sizeOnDisk"`
	} `json:"statistics"`
}

func (a *apiAlbum) counts() (files, tracks, total int, size int64) {
	if s := a.Statistics; s != nil {
		return s.TrackFileCount, s.TrackCount, s.TotalTrackCount, s.SizeOnDisk
	}
	return
}

type apiQueue struct {
	Records []apiQueueRecord `json:"records"`
}

type apiQueueRecord struct {
	arr.QueueRecord
	ArtistID int `json:"artistId"`
	AlbumID  int `json:"albumId"`
	Artist   *struct {
		ArtistName string `json:"artistName"`
	} `json:"artist"`
	Album *struct {
		Title string `json:"title"`
	} `json:"album"`
}

// Projections returned to the agent.

// tracks formats downloaded/wanted track counts, e.g. "8/10". Wanted
// tracks are the ones of monitored albums. total_tracks counts them all.
func tracks(files, wanted int) string {
	return fmt.Sprintf("%d/%d", files, wanted)
}

type artistItem struct {
	ID        int     `json:"id"`
	Name      string  `json:"name"`
	MBID      string  `json:"mbid"`
	Type      string  `json:"type,omitempty"`
	Status    string  `json:"status,omitempty"`
	Monitored bool    `json:"monitored"`
	Albums    int     `json:"albums"`
	Tracks    string  `json:"tracks"`
	Total     int     `json:"total_tracks"`
	SizeGB    float64 `json:"size_gb,omitempty"`
}

func toArtistItem(a *apiArtist) artistItem {
	albums, files, wanted, total, size := a.counts()
	return artistItem{
		ID:        a.ID,
		Name:      a.ArtistName,
		MBID:      a.ForeignArtistID,
		Type:      a.ArtistType,
		Status:    a.Status,
		Monitored: a.Monitored,
		Albums:    albums,
		Tracks:    tracks(files, wanted),
		Total:     total,
		SizeGB:    arr.GB(size),
	}
}

type artistLookupItem struct {
	Name           string   `json:"name"`
	MBID           string   `json:"mbid"`
	Disambiguation string   `json:"disambiguation,omitempty"`
	Type           string   `json:"type,omitempty"`
	InLibrary      bool     `json:"in_library"`
	ID             int      `json:"id,omitempty"`
	Genres         []string `json:"genres,omitempty"`
	Overview       string   `json:"overview,omitempty"`
}

type albumLookupItem struct {
	Title       string `json:"title"`
	Artist      string `json:"artist,omitempty"`
	ArtistMBID  string `json:"artist_mbid,omitempty"`
	MBID        string `json:"mbid"`
	Type        string `json:"type,omitempty"`
	ReleaseDate string `json:"release_date,omitempty"`
	InLibrary   bool   `json:"in_library"`
	ID          int    `json:"id,omitempty"`
}

type artistDetail struct {
	artistItem
	Disambiguation  string     `json:"disambiguation,omitempty"`
	QualityProfile  string     `json:"quality_profile,omitempty"`
	MetadataProfile string     `json:"metadata_profile,omitempty"`
	Path            string     `json:"path,omitempty"`
	Tags            []string   `json:"tags,omitempty"`
	Genres          []string   `json:"genres,omitempty"`
	Added           string     `json:"added,omitempty"`
	Overview        string     `json:"overview,omitempty"`
	Queue           []queueRow `json:"queue,omitempty"`
}

type albumItem struct {
	ID          int     `json:"id"`
	Title       string  `json:"title"`
	ArtistID    int     `json:"artist_id"`
	Artist      string  `json:"artist,omitempty"`
	Type        string  `json:"type,omitempty"`
	ReleaseDate string  `json:"release_date,omitempty"`
	Monitored   bool    `json:"monitored"`
	Tracks      string  `json:"tracks"`
	Total       int     `json:"total_tracks"`
	SizeGB      float64 `json:"size_gb,omitempty"`
}

func toAlbumItem(a *apiAlbum) albumItem {
	files, wanted, total, size := a.counts()
	it := albumItem{
		ID:          a.ID,
		Title:       a.Title,
		ArtistID:    a.ArtistID,
		Type:        a.AlbumType,
		ReleaseDate: arr.Date(a.ReleaseDate),
		Monitored:   a.Monitored,
		Tracks:      tracks(files, wanted),
		Total:       total,
		SizeGB:      arr.GB(size),
	}
	if a.Artist != nil {
		it.Artist = a.Artist.ArtistName
	}
	return it
}

type queueRow struct {
	ArtistID int    `json:"artist_id"`
	Artist   string `json:"artist,omitempty"`
	AlbumID  int    `json:"album_id,omitempty"`
	Album    string `json:"album,omitempty"`
	arr.QueueItem
}
