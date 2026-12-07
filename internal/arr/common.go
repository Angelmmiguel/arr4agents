package arr

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Angelmmiguel/arr4agents/internal/registry"
)

// Endpoints and helpers shared by the *arr apps, which have the same API
// for system status, health, tags, quality profiles, root folders, queue
// and commands.

// Profile is a quality or metadata profile.
type Profile struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

// Tag is a tag label.
type Tag struct {
	ID    int    `json:"id"`
	Label string `json:"label"`
}

// RootFolder is a library folder.
type RootFolder struct {
	ID                       int    `json:"id"`
	Path                     string `json:"path"`
	FreeSpace                int64  `json:"freeSpace"`
	DefaultQualityProfileID  int    `json:"defaultQualityProfileId"`
	DefaultMetadataProfileID int    `json:"defaultMetadataProfileId"`
}

// Command is a queued background command.
type Command struct {
	ID     int    `json:"id"`
	Name   string `json:"name"`
	Status string `json:"status"`
}

// StatusResult is the projection of the status action.
type StatusResult struct {
	Version string   `json:"version"`
	Health  []string `json:"health"`
}

// Status returns the app version and its health warnings.
func (c *Client) Status(ctx context.Context) (StatusResult, error) {
	var st struct {
		Version string `json:"version"`
	}
	if err := c.Get(ctx, "/system/status", nil, &st); err != nil {
		return StatusResult{}, err
	}
	var health []struct {
		Type    string `json:"type"`
		Message string `json:"message"`
	}
	if err := c.Get(ctx, "/health", nil, &health); err != nil {
		return StatusResult{}, err
	}
	res := StatusResult{Version: st.Version, Health: []string{}}
	for _, h := range health {
		res.Health = append(res.Health, h.Type+": "+h.Message)
	}
	return res, nil
}

// Profiles lists the profiles at path, e.g. /qualityprofile.
func (c *Client) Profiles(ctx context.Context, path string) ([]Profile, error) {
	var out []Profile
	err := c.Get(ctx, path, nil, &out)
	return out, err
}

// Tags lists every tag.
func (c *Client) Tags(ctx context.Context) ([]Tag, error) {
	var out []Tag
	err := c.Get(ctx, "/tag", nil, &out)
	return out, err
}

// RootFolders lists the root folders.
func (c *Client) RootFolders(ctx context.Context) ([]RootFolder, error) {
	var out []RootFolder
	err := c.Get(ctx, "/rootfolder", nil, &out)
	return out, err
}

// Command queues a command, e.g. {"name": "MoviesSearch", "movieIds": [1]}.
func (c *Client) Command(ctx context.Context, body map[string]any) (Command, error) {
	var cmd Command
	err := c.Post(ctx, "/command", nil, body, &cmd)
	return cmd, err
}

// TagLabels returns the labels of the tag ids.
func (c *Client) TagLabels(ctx context.Context, ids []int) ([]string, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	tags, err := c.Tags(ctx)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, t := range tags {
		if slices.Contains(ids, t.ID) {
			out = append(out, t.Label)
		}
	}
	return out, nil
}

// ProfileName returns the name of the profile id, or "" if not found.
func ProfileName(profiles []Profile, id int) string {
	for _, p := range profiles {
		if p.ID == id {
			return p.Name
		}
	}
	return ""
}

// ResolveProfile finds a profile by name, case-insensitive. An empty name
// returns the profile with id def, or the first one when def is 0. arg is
// the name of the action arg, for errors.
func ResolveProfile(profiles []Profile, name string, def int, arg string) (Profile, error) {
	if len(profiles) == 0 {
		return Profile{}, fmt.Errorf("no %ss configured", strings.ReplaceAll(arg, "_", " "))
	}
	if name == "" {
		for _, p := range profiles {
			if p.ID == def {
				return p, nil
			}
		}
		return profiles[0], nil
	}
	for _, p := range profiles {
		if strings.EqualFold(p.Name, name) {
			return p, nil
		}
	}
	return Profile{}, &registry.ArgsError{Msg: fmt.Sprintf("unknown %s %q. Available: %s", arg, name, Names(profiles, func(p Profile) string { return p.Name }))}
}

// ResolveRootFolder finds a root folder by path. An empty path returns the
// first folder.
func ResolveRootFolder(folders []RootFolder, path string) (RootFolder, error) {
	if len(folders) == 0 {
		return RootFolder{}, errors.New("no root folders configured")
	}
	if path == "" {
		return folders[0], nil
	}
	for _, f := range folders {
		if strings.TrimRight(f.Path, "/") == strings.TrimRight(path, "/") {
			return f, nil
		}
	}
	return RootFolder{}, &registry.ArgsError{Msg: fmt.Sprintf("unknown root_folder %q. Available: %s", path, Names(folders, func(f RootFolder) string { return f.Path }))}
}

// ResolveTags returns the ids of existing tag labels, case-insensitive.
func (c *Client) ResolveTags(ctx context.Context, labels []string) ([]int, error) {
	ids := []int{}
	if len(labels) == 0 {
		return ids, nil
	}
	tags, err := c.Tags(ctx)
	if err != nil {
		return nil, err
	}
	for _, l := range labels {
		i := slices.IndexFunc(tags, func(t Tag) bool { return strings.EqualFold(t.Label, l) })
		if i < 0 {
			return nil, &registry.ArgsError{Msg: fmt.Sprintf("unknown tag %q. Available: %s", l, Names(tags, func(t Tag) string { return t.Label }))}
		}
		ids = append(ids, tags[i].ID)
	}
	return ids, nil
}

// Options is the common part of the options action.
type Options struct {
	QualityProfiles []string         `json:"quality_profiles"`
	RootFolders     []RootFolderInfo `json:"root_folders"`
	Tags            []string         `json:"tags"`
}

// RootFolderInfo is a root folder as shown to the agent.
type RootFolderInfo struct {
	Path   string  `json:"path"`
	FreeGB float64 `json:"free_gb"`
}

// LoadOptions returns the quality profiles, root folders and tags.
func (c *Client) LoadOptions(ctx context.Context) (Options, error) {
	res := Options{QualityProfiles: []string{}, RootFolders: []RootFolderInfo{}, Tags: []string{}}
	profiles, err := c.Profiles(ctx, "/qualityprofile")
	if err != nil {
		return res, err
	}
	folders, err := c.RootFolders(ctx)
	if err != nil {
		return res, err
	}
	tags, err := c.Tags(ctx)
	if err != nil {
		return res, err
	}
	for _, p := range profiles {
		res.QualityProfiles = append(res.QualityProfiles, p.Name)
	}
	for _, f := range folders {
		res.RootFolders = append(res.RootFolders, RootFolderInfo{Path: f.Path, FreeGB: GB(f.FreeSpace)})
	}
	for _, t := range tags {
		res.Tags = append(res.Tags, t.Label)
	}
	return res, nil
}

// QueueRecord holds the queue fields shared by the *arr apps. Services
// embed it in their own record type.
type QueueRecord struct {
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
	Quality                 Quality `json:"quality"`
	StatusMessages          []struct {
		Messages []string `json:"messages"`
	} `json:"statusMessages"`
}

// Quality is the quality of a file or release.
type Quality struct {
	Quality struct {
		Name string `json:"name"`
	} `json:"quality"`
}

// QueueItem is the common projection of a queue record.
type QueueItem struct {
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

// Item projects the record, with up to 3 status messages.
func (r *QueueRecord) Item() QueueItem {
	it := QueueItem{
		Release:        r.Title,
		Status:         r.Status,
		State:          r.TrackedDownloadState,
		Health:         r.TrackedDownloadStatus,
		SizeGB:         GB(int64(r.Size)),
		TimeLeft:       r.TimeLeft,
		ETA:            r.EstimatedCompletionTime,
		Quality:        r.Quality.Quality.Name,
		DownloadClient: r.DownloadClient,
		Indexer:        r.Indexer,
		Protocol:       r.Protocol,
	}
	if r.Size > 0 {
		it.Progress = int((r.Size - r.SizeLeft) * 100 / r.Size)
	}
	if r.ErrorMessage != "" {
		it.Messages = append(it.Messages, r.ErrorMessage)
	}
	for _, sm := range r.StatusMessages {
		for _, msg := range sm.Messages {
			if len(it.Messages) < 3 {
				it.Messages = append(it.Messages, msg)
			}
		}
	}
	return it
}

// Queue fetches every queue record, up to 500, into out. query adds
// service-specific parameters like includeMovie.
func (c *Client) Queue(ctx context.Context, query map[string]string, out any) error {
	q := map[string][]string{"page": {"1"}, "pageSize": {"500"}}
	for k, v := range query {
		q[k] = []string{v}
	}
	return c.Get(ctx, "/queue", q, out)
}

// Date returns the date part of an ISO timestamp.
func Date(ts string) string {
	if len(ts) >= 10 {
		return ts[:10]
	}
	return ts
}

// WithYear formats "Title (Year)", or the title alone when year is 0.
func WithYear(title string, year int) string {
	if year > 0 {
		return title + " (" + strconv.Itoa(year) + ")"
	}
	return title
}

// Names joins the names of items, for error messages.
func Names[T any](items []T, name func(T) string) string {
	out := make([]string, len(items))
	for i, it := range items {
		out[i] = name(it)
	}
	return strings.Join(out, ", ")
}

// Window parses the start and days args of calendar actions. An empty start
// means today. days is clamped to [1, maxDays].
func Window(start string, days, maxDays int, now time.Time) (from, to time.Time, err error) {
	from = now.UTC().Truncate(24 * time.Hour)
	if start != "" {
		if from, err = time.Parse(time.DateOnly, start); err != nil {
			return from, to, &registry.ArgsError{Msg: `arg "start" must be a date like 2026-01-31`}
		}
	}
	return from, from.AddDate(0, 0, min(max(days, 1), maxDays)), nil
}
