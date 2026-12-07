package sonarr

import (
	"fmt"

	"github.com/Angelmmiguel/arr4agents/internal/arr"
)

// Upstream API types. Only the fields arr4agents uses are decoded.

type apiSeries struct {
	ID               int         `json:"id"`
	Title            string      `json:"title"`
	SortTitle        string      `json:"sortTitle"`
	Year             int         `json:"year"`
	TVDBID           int         `json:"tvdbId"`
	IMDBID           string      `json:"imdbId"`
	Status           string      `json:"status"`
	Overview         string      `json:"overview"`
	Network          string      `json:"network"`
	Monitored        bool        `json:"monitored"`
	SeriesType       string      `json:"seriesType"`
	QualityProfileID int         `json:"qualityProfileId"`
	Path             string      `json:"path"`
	Runtime          int         `json:"runtime"`
	Genres           []string    `json:"genres"`
	Tags             []int       `json:"tags"`
	Added            string      `json:"added"`
	FirstAired       string      `json:"firstAired"`
	NextAiring       string      `json:"nextAiring"`
	PreviousAiring   string      `json:"previousAiring"`
	Seasons          []apiSeason `json:"seasons"`
	Statistics       *stats      `json:"statistics"`
}

type apiSeason struct {
	SeasonNumber int    `json:"seasonNumber"`
	Monitored    bool   `json:"monitored"`
	Statistics   *stats `json:"statistics"`
}

type stats struct {
	SeasonCount       int   `json:"seasonCount"`
	EpisodeFileCount  int   `json:"episodeFileCount"`
	EpisodeCount      int   `json:"episodeCount"`
	TotalEpisodeCount int   `json:"totalEpisodeCount"`
	SizeOnDisk        int64 `json:"sizeOnDisk"`
}

func (s *apiSeries) stats() stats {
	if s.Statistics == nil {
		return stats{}
	}
	return *s.Statistics
}

// missing reports whether a monitored series lacks aired, monitored episodes.
func (s *apiSeries) missing() bool {
	st := s.stats()
	return s.Monitored && st.EpisodeFileCount < st.EpisodeCount
}

type apiEpisode struct {
	ID            int    `json:"id"`
	SeriesID      int    `json:"seriesId"`
	SeasonNumber  int    `json:"seasonNumber"`
	EpisodeNumber int    `json:"episodeNumber"`
	Title         string `json:"title"`
	AirDateUTC    string `json:"airDateUtc"`
	Monitored     bool   `json:"monitored"`
	HasFile       bool   `json:"hasFile"`
	EpisodeFile   *struct {
		Size    int64       `json:"size"`
		Quality arr.Quality `json:"quality"`
	} `json:"episodeFile"`
	Series *struct {
		Title string `json:"title"`
		Year  int    `json:"year"`
	} `json:"series"`
}

func (e *apiEpisode) code() string {
	return fmt.Sprintf("S%02dE%02d", e.SeasonNumber, e.EpisodeNumber)
}

type apiQueue struct {
	Records []apiQueueRecord `json:"records"`
}

type apiQueueRecord struct {
	arr.QueueRecord
	SeriesID  int `json:"seriesId"`
	EpisodeID int `json:"episodeId"`
	Series    *struct {
		Title string `json:"title"`
		Year  int    `json:"year"`
	} `json:"series"`
	Episode *struct {
		SeasonNumber  int    `json:"seasonNumber"`
		EpisodeNumber int    `json:"episodeNumber"`
		Title         string `json:"title"`
	} `json:"episode"`
}

// Projections returned to the agent.

type seriesItem struct {
	ID        int     `json:"id"`
	Title     string  `json:"title"`
	Year      int     `json:"year,omitempty"`
	TVDBID    int     `json:"tvdb_id"`
	Status    string  `json:"status,omitempty"`
	Network   string  `json:"network,omitempty"`
	Monitored bool    `json:"monitored"`
	Seasons   int     `json:"seasons"`
	Episodes  string  `json:"episodes"`
	Total     int     `json:"total_episodes"`
	SizeGB    float64 `json:"size_gb,omitempty"`
}

// episodes formats downloaded/wanted episode counts, e.g. "8/10". Wanted
// episodes are the monitored ones that aired. total_episodes counts them all.
func episodes(st stats) string {
	return fmt.Sprintf("%d/%d", st.EpisodeFileCount, st.EpisodeCount)
}

func toSeriesItem(s *apiSeries) seriesItem {
	st := s.stats()
	return seriesItem{
		ID:        s.ID,
		Title:     s.Title,
		Year:      s.Year,
		TVDBID:    s.TVDBID,
		Status:    s.Status,
		Network:   s.Network,
		Monitored: s.Monitored,
		Seasons:   st.SeasonCount,
		Episodes:  episodes(st),
		Total:     st.TotalEpisodeCount,
		SizeGB:    arr.GB(st.SizeOnDisk),
	}
}

type lookupItem struct {
	Title     string   `json:"title"`
	Year      int      `json:"year,omitempty"`
	TVDBID    int      `json:"tvdb_id"`
	IMDBID    string   `json:"imdb_id,omitempty"`
	InLibrary bool     `json:"in_library"`
	ID        int      `json:"id,omitempty"`
	Status    string   `json:"status,omitempty"`
	Network   string   `json:"network,omitempty"`
	Seasons   int      `json:"seasons,omitempty"`
	Genres    []string `json:"genres,omitempty"`
	Overview  string   `json:"overview,omitempty"`
}

type seriesDetail struct {
	ID             int          `json:"id"`
	Title          string       `json:"title"`
	Year           int          `json:"year,omitempty"`
	TVDBID         int          `json:"tvdb_id"`
	IMDBID         string       `json:"imdb_id,omitempty"`
	Status         string       `json:"status,omitempty"`
	Network        string       `json:"network,omitempty"`
	Monitored      bool         `json:"monitored"`
	SeriesType     string       `json:"series_type,omitempty"`
	QualityProfile string       `json:"quality_profile,omitempty"`
	Path           string       `json:"path,omitempty"`
	Episodes       string       `json:"episodes"`
	Total          int          `json:"total_episodes"`
	SizeGB         float64      `json:"size_gb,omitempty"`
	Seasons        []seasonInfo `json:"seasons"`
	Tags           []string     `json:"tags,omitempty"`
	Genres         []string     `json:"genres,omitempty"`
	Runtime        int          `json:"runtime_min,omitempty"`
	FirstAired     string       `json:"first_aired,omitempty"`
	PreviousAiring string       `json:"previous_airing,omitempty"`
	NextAiring     string       `json:"next_airing,omitempty"`
	Added          string       `json:"added,omitempty"`
	Overview       string       `json:"overview,omitempty"`
	Queue          []queueRow   `json:"queue,omitempty"`
}

type seasonInfo struct {
	Season    int     `json:"season"`
	Monitored bool    `json:"monitored"`
	Episodes  string  `json:"episodes"`
	Total     int     `json:"total_episodes"`
	SizeGB    float64 `json:"size_gb,omitempty"`
}

type episodeItem struct {
	ID        int     `json:"id"`
	Episode   string  `json:"episode"`
	Title     string  `json:"title,omitempty"`
	AirDate   string  `json:"air_date,omitempty"`
	Monitored bool    `json:"monitored"`
	HasFile   bool    `json:"has_file"`
	Quality   string  `json:"quality,omitempty"`
	SizeGB    float64 `json:"size_gb,omitempty"`
}

func toEpisodeItem(e *apiEpisode) episodeItem {
	it := episodeItem{
		ID:        e.ID,
		Episode:   e.code(),
		Title:     e.Title,
		AirDate:   arr.Date(e.AirDateUTC),
		Monitored: e.Monitored,
		HasFile:   e.HasFile,
	}
	if e.EpisodeFile != nil {
		it.Quality = e.EpisodeFile.Quality.Quality.Name
		it.SizeGB = arr.GB(e.EpisodeFile.Size)
	}
	return it
}

// seriesEpisode is an episode listed across series.
type seriesEpisode struct {
	SeriesID int    `json:"series_id"`
	Series   string `json:"series,omitempty"`
	episodeItem
}

func toSeriesEpisode(e *apiEpisode) seriesEpisode {
	se := seriesEpisode{SeriesID: e.SeriesID, episodeItem: toEpisodeItem(e)}
	if e.Series != nil {
		se.Series = arr.WithYear(e.Series.Title, e.Series.Year)
	}
	return se
}

type queueRow struct {
	SeriesID  int    `json:"series_id"`
	Series    string `json:"series,omitempty"`
	EpisodeID int    `json:"episode_id,omitempty"`
	Episode   string `json:"episode,omitempty"`
	arr.QueueItem
}
