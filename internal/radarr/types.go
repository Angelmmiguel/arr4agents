package radarr

import "github.com/Angelmmiguel/arr4agents/internal/arr"

// Upstream API types. Only the fields arr4agents uses are decoded.

type apiMovie struct {
	ID                  int      `json:"id"`
	Title               string   `json:"title"`
	SortTitle           string   `json:"sortTitle"`
	Year                int      `json:"year"`
	TMDBID              int      `json:"tmdbId"`
	IMDBID              string   `json:"imdbId"`
	Status              string   `json:"status"`
	Overview            string   `json:"overview"`
	Monitored           bool     `json:"monitored"`
	HasFile             *bool    `json:"hasFile"`
	IsAvailable         bool     `json:"isAvailable"`
	MinimumAvailability string   `json:"minimumAvailability"`
	QualityProfileID    int      `json:"qualityProfileId"`
	Path                string   `json:"path"`
	SizeOnDisk          int64    `json:"sizeOnDisk"`
	Runtime             int      `json:"runtime"`
	Genres              []string `json:"genres"`
	Tags                []int    `json:"tags"`
	Added               string   `json:"added"`
	InCinemas           string   `json:"inCinemas"`
	DigitalRelease      string   `json:"digitalRelease"`
	PhysicalRelease     string   `json:"physicalRelease"`
	Ratings             struct {
		IMDB struct {
			Value float64 `json:"value"`
		} `json:"imdb"`
		TMDB struct {
			Value float64 `json:"value"`
		} `json:"tmdb"`
	} `json:"ratings"`
	MovieFile *struct {
		RelativePath string  `json:"relativePath"`
		Size         int64   `json:"size"`
		Quality      quality `json:"quality"`
	} `json:"movieFile"`
	// Radarr v5 reports file statistics separately.
	Statistics *struct {
		MovieFileCount int   `json:"movieFileCount"`
		SizeOnDisk     int64 `json:"sizeOnDisk"`
	} `json:"statistics"`
}

type quality struct {
	Quality struct {
		Name string `json:"name"`
	} `json:"quality"`
}

func (m *apiMovie) hasFile() bool {
	if m.HasFile != nil {
		return *m.HasFile
	}
	if m.Statistics != nil {
		return m.Statistics.MovieFileCount > 0
	}
	return m.MovieFile != nil
}

func (m *apiMovie) size() int64 {
	if m.Statistics != nil && m.Statistics.SizeOnDisk > m.SizeOnDisk {
		return m.Statistics.SizeOnDisk
	}
	return m.SizeOnDisk
}

func (m *apiMovie) fileQuality() string {
	if m.MovieFile == nil {
		return ""
	}
	return m.MovieFile.Quality.Quality.Name
}

type apiQueue struct {
	TotalRecords int              `json:"totalRecords"`
	Records      []apiQueueRecord `json:"records"`
}

type apiQueueRecord struct {
	MovieID int `json:"movieId"`
	Movie   *struct {
		Title string `json:"title"`
		Year  int    `json:"year"`
	} `json:"movie"`
	Title                   string  `json:"title"`
	Status                  string  `json:"status"`
	TrackedDownloadStatus   string  `json:"trackedDownloadStatus"`
	TrackedDownloadState    string  `json:"trackedDownloadState"`
	Size                    float64 `json:"size"`
	SizeLeft                float64 `json:"sizeleft"`
	TimeLeft                string  `json:"timeleft"`
	EstimatedCompletionTime string  `json:"estimatedCompletionTime"`
	DownloadClient          string  `json:"downloadClient"`
	Indexer                 string  `json:"indexer"`
	Protocol                string  `json:"protocol"`
	ErrorMessage            string  `json:"errorMessage"`
	Quality                 quality `json:"quality"`
	StatusMessages          []struct {
		Title    string   `json:"title"`
		Messages []string `json:"messages"`
	} `json:"statusMessages"`
}

type apiProfile struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

type apiRootFolder struct {
	Path       string `json:"path"`
	FreeSpace  int64  `json:"freeSpace"`
	Accessible bool   `json:"accessible"`
}

type apiTag struct {
	ID    int    `json:"id"`
	Label string `json:"label"`
}

type apiHealth struct {
	Source  string `json:"source"`
	Type    string `json:"type"`
	Message string `json:"message"`
}

type apiCommand struct {
	ID     int    `json:"id"`
	Name   string `json:"name"`
	Status string `json:"status"`
}

// Projections returned to the agent.

type movieItem struct {
	ID        int     `json:"id"`
	Title     string  `json:"title"`
	Year      int     `json:"year,omitempty"`
	TMDBID    int     `json:"tmdb_id"`
	Status    string  `json:"status,omitempty"`
	Monitored bool    `json:"monitored"`
	HasFile   bool    `json:"has_file"`
	Quality   string  `json:"quality,omitempty"`
	SizeGB    float64 `json:"size_gb,omitempty"`
}

func toMovieItem(m *apiMovie) movieItem {
	return movieItem{
		ID:        m.ID,
		Title:     m.Title,
		Year:      m.Year,
		TMDBID:    m.TMDBID,
		Status:    m.Status,
		Monitored: m.Monitored,
		HasFile:   m.hasFile(),
		Quality:   m.fileQuality(),
		SizeGB:    arr.GB(m.size()),
	}
}

type lookupItem struct {
	Title     string   `json:"title"`
	Year      int      `json:"year,omitempty"`
	TMDBID    int      `json:"tmdb_id"`
	IMDBID    string   `json:"imdb_id,omitempty"`
	InLibrary bool     `json:"in_library"`
	ID        int      `json:"id,omitempty"`
	Status    string   `json:"status,omitempty"`
	Runtime   int      `json:"runtime_min,omitempty"`
	Genres    []string `json:"genres,omitempty"`
	Overview  string   `json:"overview,omitempty"`
}

type movieDetail struct {
	ID                  int        `json:"id"`
	Title               string     `json:"title"`
	Year                int        `json:"year,omitempty"`
	TMDBID              int        `json:"tmdb_id"`
	IMDBID              string     `json:"imdb_id,omitempty"`
	Status              string     `json:"status,omitempty"`
	Monitored           bool       `json:"monitored"`
	Available           bool       `json:"available"`
	HasFile             bool       `json:"has_file"`
	MinimumAvailability string     `json:"minimum_availability,omitempty"`
	QualityProfile      string     `json:"quality_profile,omitempty"`
	Path                string     `json:"path,omitempty"`
	SizeGB              float64    `json:"size_gb,omitempty"`
	File                *fileInfo  `json:"file,omitempty"`
	Tags                []string   `json:"tags,omitempty"`
	Genres              []string   `json:"genres,omitempty"`
	Runtime             int        `json:"runtime_min,omitempty"`
	Ratings             *ratings   `json:"ratings,omitempty"`
	InCinemas           string     `json:"in_cinemas,omitempty"`
	DigitalRelease      string     `json:"digital_release,omitempty"`
	PhysicalRelease     string     `json:"physical_release,omitempty"`
	Added               string     `json:"added,omitempty"`
	Overview            string     `json:"overview,omitempty"`
	Queue               []queueRow `json:"queue,omitempty"`
}

type fileInfo struct {
	RelativePath string  `json:"relative_path"`
	Quality      string  `json:"quality,omitempty"`
	SizeGB       float64 `json:"size_gb"`
}

type ratings struct {
	IMDB float64 `json:"imdb,omitempty"`
	TMDB float64 `json:"tmdb,omitempty"`
}

type queueRow struct {
	MovieID        int      `json:"movie_id"`
	Movie          string   `json:"movie,omitempty"`
	Release        string   `json:"release,omitempty"`
	Status         string   `json:"status"`
	State          string   `json:"state,omitempty"`
	Health         string   `json:"health,omitempty"`
	Progress       int      `json:"progress_pct"`
	SizeGB         float64  `json:"size_gb,omitempty"`
	TimeLeft       string   `json:"time_left,omitempty"`
	ETA            string   `json:"eta,omitempty"`
	Quality        string   `json:"quality,omitempty"`
	DownloadClient string   `json:"download_client,omitempty"`
	Indexer        string   `json:"indexer,omitempty"`
	Protocol       string   `json:"protocol,omitempty"`
	Messages       []string `json:"messages,omitempty"`
}

type calendarItem struct {
	ID              int    `json:"id"`
	Title           string `json:"title"`
	Year            int    `json:"year,omitempty"`
	Monitored       bool   `json:"monitored"`
	HasFile         bool   `json:"has_file"`
	InCinemas       string `json:"in_cinemas,omitempty"`
	DigitalRelease  string `json:"digital_release,omitempty"`
	PhysicalRelease string `json:"physical_release,omitempty"`
}
