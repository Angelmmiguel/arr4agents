package qbittorrent

import (
	"cmp"
	"context"
	"fmt"
	"math"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Angelmmiguel/arr4agents/internal/arr"
	"github.com/Angelmmiguel/arr4agents/internal/registry"
)

// apiTorrent is a torrent from /torrents/info and /sync/maindata.
type apiTorrent struct {
	Hash          string  `json:"hash"`
	Name          string  `json:"name"`
	State         string  `json:"state"`
	Progress      float64 `json:"progress"`
	Size          int64   `json:"size"` // selected files
	TotalSize     int64   `json:"total_size"`
	Downloaded    int64   `json:"downloaded"`
	Uploaded      int64   `json:"uploaded"`
	DLSpeed       int64   `json:"dlspeed"`
	UPSpeed       int64   `json:"upspeed"`
	ETA           int64   `json:"eta"`
	Ratio         float64 `json:"ratio"`
	Category      string  `json:"category"`
	Tags          string  `json:"tags"`
	AddedOn       int64   `json:"added_on"`
	CompletionOn  int64   `json:"completion_on"`
	LastActivity  int64   `json:"last_activity"`
	SavePath      string  `json:"save_path"`
	ContentPath   string  `json:"content_path"`
	NumSeeds      int     `json:"num_seeds"`
	NumLeechs     int     `json:"num_leechs"`
	NumComplete   int     `json:"num_complete"`
	NumIncomplete int     `json:"num_incomplete"`
	Availability  float64 `json:"availability"`
	SeedingTime   int64   `json:"seeding_time"`
	Tracker       string  `json:"tracker"`
}

// Friendly states. qBittorrent has many more, and renamed paused to stopped
// in 5.0.
const (
	stDownloading = "downloading"
	stMetadata    = "fetching metadata"
	stStalled     = "stalled"
	stQueued      = "queued"
	stStopped     = "stopped"
	stSeeding     = "seeding"
	stCompleted   = "completed"
	stChecking    = "checking"
	stMoving      = "moving"
	stError       = "error"
	stMissing     = "missing files"
)

func friendlyState(s string) string {
	switch s {
	case "downloading", "forcedDL", "allocating":
		return stDownloading
	case "metaDL", "forcedMetaDL":
		return stMetadata
	case "stalledDL":
		return stStalled
	case "queuedDL", "queuedUP":
		return stQueued
	case "pausedDL", "stoppedDL":
		return stStopped
	case "uploading", "forcedUP", "stalledUP":
		return stSeeding
	case "pausedUP", "stoppedUP":
		return stCompleted
	case "checkingDL", "checkingUP", "checkingResumeData":
		return stChecking
	case "moving":
		return stMoving
	case "error":
		return stError
	case "missingFiles":
		return stMissing
	}
	return s
}

// torrentItem is the compact projection of a torrent.
type torrentItem struct {
	Hash     string   `json:"hash"`
	Name     string   `json:"name"`
	State    string   `json:"state"`
	Progress float64  `json:"progress"` // percent
	Size     string   `json:"size"`
	Down     string   `json:"down,omitempty"`
	Up       string   `json:"up,omitempty"`
	ETA      string   `json:"eta,omitempty"`
	Ratio    float64  `json:"ratio"`
	Seeds    int      `json:"seeds"`
	Peers    int      `json:"peers"`
	Category string   `json:"category,omitempty"`
	Tags     []string `json:"tags,omitempty"`
	Added    string   `json:"added"`
}

func round(f float64, decimals int) float64 {
	p := math.Pow(10, float64(decimals))
	return math.Floor(f*p) / p
}

func (t apiTorrent) item() torrentItem {
	it := torrentItem{
		Hash:     t.Hash,
		Name:     t.Name,
		State:    friendlyState(t.State),
		Progress: round(t.Progress*100, 1),
		Size:     torrentSize(t.Size),
		Down:     speed(t.DLSpeed),
		Up:       speed(t.UPSpeed),
		Ratio:    round(t.Ratio, 2),
		Seeds:    t.NumSeeds,
		Peers:    t.NumLeechs,
		Category: t.Category,
		Tags:     splitTags(t.Tags),
		Added:    date(t.AddedOn),
	}
	if t.Progress < 1 {
		it.ETA = duration(t.ETA)
	}
	return it
}

func (q *qbit) list(ctx context.Context, query url.Values) ([]apiTorrent, error) {
	var list []apiTorrent
	if err := q.c.get(ctx, "/torrents/info", query, &list); err != nil {
		return nil, err
	}
	return list, nil
}

var hashRe = regexp.MustCompile(`^([0-9a-f]{40}|[0-9a-f]{64})$`)

// checkHashes normalizes hashes and checks they look like torrent hashes.
func checkHashes(arg string, hashes []string) ([]string, error) {
	if len(hashes) == 0 {
		return nil, &registry.ArgsError{Msg: fmt.Sprintf("arg %q needs at least one hash. Find hashes with query qbittorrent torrents", arg)}
	}
	out := make([]string, len(hashes))
	for i, h := range hashes {
		h = strings.ToLower(strings.TrimSpace(h))
		if !hashRe.MatchString(h) {
			return nil, &registry.ArgsError{Msg: fmt.Sprintf("%q is not a torrent hash: hashes are 40 hex characters. Find them with query qbittorrent torrents", hashes[i])}
		}
		out[i] = h
	}
	return out, nil
}

// one returns the torrent with the given hash.
func (q *qbit) one(ctx context.Context, hash string) (*apiTorrent, error) {
	hashes, err := checkHashes("hash", []string{hash})
	if err != nil {
		return nil, err
	}
	list, err := q.list(ctx, url.Values{"hashes": hashes})
	if err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return nil, fmt.Errorf("no torrent with hash %s. Find hashes with query qbittorrent torrents", hashes[0])
	}
	return &list[0], nil
}

// status

type serverState struct {
	ConnectionStatus  string `json:"connection_status"`
	DHTNodes          int    `json:"dht_nodes"`
	DLInfoSpeed       int64  `json:"dl_info_speed"`
	UPInfoSpeed       int64  `json:"up_info_speed"`
	DLRateLimit       int64  `json:"dl_rate_limit"`
	UPRateLimit       int64  `json:"up_rate_limit"`
	FreeSpaceOnDisk   int64  `json:"free_space_on_disk"`
	UseAltSpeedLimits bool   `json:"use_alt_speed_limits"`
	GlobalRatio       string `json:"global_ratio"`
}

func (q *qbit) status(ctx context.Context, _ struct{}) (any, error) {
	var version, api string
	if err := q.c.get(ctx, "/app/version", nil, &version); err != nil {
		return nil, err
	}
	if err := q.c.get(ctx, "/app/webapiVersion", nil, &api); err != nil {
		return nil, err
	}
	var main struct {
		ServerState serverState           `json:"server_state"`
		Torrents    map[string]apiTorrent `json:"torrents"`
	}
	if err := q.c.get(ctx, "/sync/maindata", nil, &main); err != nil {
		return nil, err
	}
	s := main.ServerState
	counts := map[string]int{}
	for _, t := range main.Torrents {
		counts[friendlyState(t.State)]++
	}
	out := map[string]any{
		"version":            version,
		"api_version":        api,
		"connection":         s.ConnectionStatus,
		"dht_nodes":          s.DHTNodes,
		"download_speed":     speed(s.DLInfoSpeed),
		"upload_speed":       speed(s.UPInfoSpeed),
		"download_limit":     limit(s.DLRateLimit),
		"upload_limit":       limit(s.UPRateLimit),
		"alternative_limits": s.UseAltSpeedLimits,
		"free_space":         size(s.FreeSpaceOnDisk),
		"global_ratio":       s.GlobalRatio,
		"torrents":           len(main.Torrents),
		"by_state":           counts,
	}
	if out["download_speed"] == "" {
		out["download_speed"] = "0 B/s"
	}
	if out["upload_speed"] == "" {
		out["upload_speed"] = "0 B/s"
	}
	var warnings []string
	switch s.ConnectionStatus {
	case "firewalled":
		warnings = append(warnings, "firewalled: the listening port isn't reachable from the internet, so fewer peers can connect")
	case "disconnected":
		warnings = append(warnings, "disconnected: qBittorrent has no network connection")
	}
	if n := counts[stError] + counts[stMissing]; n > 0 {
		warnings = append(warnings, fmt.Sprintf("%d torrents with errors: list them with query qbittorrent torrents {\"status\": \"errored\"}, and find why with query qbittorrent log", n))
	}
	if len(warnings) > 0 {
		out["warnings"] = warnings
	}
	return out, nil
}

// torrents

type torrentsArgs struct {
	Filter   string `json:"filter" help:"text the name must contain"`
	Status   string `json:"status" default:"all" enum:"all,downloading,seeding,completed,stopped,active,stalled,errored" help:"downloading: not finished and not stopped. completed: fully downloaded, seeding or not. active: transferring data now. stalled: downloading with no peers"`
	Category string `json:"category" help:"only torrents in this category, e.g. radarr"`
	Tag      string `json:"tag" help:"only torrents with this tag"`
	Sort     string `json:"sort" default:"added" enum:"added,name,progress,size,ratio,speed" help:"added: newest first. speed: fastest first"`
	Limit    int    `json:"limit" default:"20"`
	Offset   int    `json:"offset" default:"0"`
}

func matchStatus(t apiTorrent, status string) bool {
	st := friendlyState(t.State)
	switch status {
	case "downloading":
		return slices.Contains([]string{stDownloading, stMetadata, stStalled}, st) ||
			(t.Progress < 1 && (st == stQueued || st == stChecking))
	case "seeding":
		return st == stSeeding || (t.Progress >= 1 && st == stQueued)
	case "completed":
		return t.Progress >= 1
	case "stopped":
		return st == stStopped || st == stCompleted
	case "active":
		return t.DLSpeed > 0 || t.UPSpeed > 0
	case "stalled":
		return st == stStalled
	case "errored":
		return st == stError || st == stMissing
	}
	return true
}

func (q *qbit) torrents(ctx context.Context, a torrentsArgs) (any, error) {
	query := url.Values{}
	if a.Category != "" {
		query.Set("category", a.Category)
	}
	list, err := q.list(ctx, query)
	if err != nil {
		return nil, err
	}
	filter := strings.ToLower(a.Filter)
	var matched []apiTorrent
	for _, t := range list {
		if !matchStatus(t, a.Status) ||
			(filter != "" && !strings.Contains(strings.ToLower(t.Name), filter)) ||
			(a.Tag != "" && !slices.Contains(splitTags(t.Tags), a.Tag)) {
			continue
		}
		matched = append(matched, t)
	}
	slices.SortStableFunc(matched, func(x, y apiTorrent) int {
		switch a.Sort {
		case "name":
			return cmp.Compare(strings.ToLower(x.Name), strings.ToLower(y.Name))
		case "progress":
			return cmp.Compare(y.Progress, x.Progress)
		case "size":
			return cmp.Compare(y.Size, x.Size)
		case "ratio":
			return cmp.Compare(y.Ratio, x.Ratio)
		case "speed":
			return cmp.Compare(y.DLSpeed+y.UPSpeed, x.DLSpeed+x.UPSpeed)
		}
		return cmp.Compare(y.AddedOn, x.AddedOn)
	})
	items := make([]torrentItem, len(matched))
	for i, t := range matched {
		items[i] = t.item()
	}
	return arr.Paginate(items, a.Offset, a.Limit), nil
}

// torrent

type hashArgs struct {
	Hash string `json:"hash" required:"true" help:"torrent hash from query qbittorrent torrents"`
}

type trackerItem struct {
	URL     string `json:"url"`
	Status  string `json:"status"`
	Message string `json:"message,omitempty"`
	Seeds   int    `json:"seeds,omitempty"`
	Peers   int    `json:"peers,omitempty"`
}

func trackerStatus(s int) string {
	switch s {
	case 0:
		return "disabled"
	case 1:
		return "not contacted yet"
	case 2:
		return "working"
	case 3:
		return "updating"
	case 4:
		return "not working"
	case 5:
		return "tracker error"
	case 6:
		return "unreachable"
	}
	return fmt.Sprint(s)
}

func (q *qbit) torrent(ctx context.Context, a hashArgs) (any, error) {
	t, err := q.one(ctx, a.Hash)
	if err != nil {
		return nil, err
	}
	var props struct {
		Comment    string `json:"comment"`
		IsPrivate  *bool  `json:"is_private"`
		Pieces     int    `json:"pieces_num"`
		PiecesHave int    `json:"pieces_have"`
	}
	if err := q.c.get(ctx, "/torrents/properties", url.Values{"hash": {t.Hash}}, &props); err != nil {
		return nil, err
	}
	var trackers []struct {
		URL      string `json:"url"`
		Status   int    `json:"status"`
		Msg      string `json:"msg"`
		NumSeeds int    `json:"num_seeds"`
		NumPeers int    `json:"num_peers"`
	}
	if err := q.c.get(ctx, "/torrents/trackers", url.Values{"hash": {t.Hash}}, &trackers); err != nil {
		return nil, err
	}
	var files []struct{}
	if err := q.c.get(ctx, "/torrents/files", url.Values{"hash": {t.Hash}}, &files); err != nil {
		return nil, err
	}

	out := map[string]any{
		"hash":         t.Hash,
		"name":         t.Name,
		"state":        friendlyState(t.State),
		"progress":     round(t.Progress*100, 1),
		"size":         torrentSize(t.Size),
		"total_size":   torrentSize(t.TotalSize),
		"downloaded":   size(t.Downloaded),
		"uploaded":     size(t.Uploaded),
		"ratio":        round(t.Ratio, 2),
		"seeds":        fmt.Sprintf("%d connected, %d in swarm", t.NumSeeds, max(t.NumComplete, 0)),
		"peers":        fmt.Sprintf("%d connected, %d in swarm", t.NumLeechs, max(t.NumIncomplete, 0)),
		"availability": round(t.Availability, 2),
		"save_path":    t.SavePath,
		"content_path": t.ContentPath,
		"files":        len(files),
		"added":        date(t.AddedOn),
	}
	if t.Progress < 1 {
		if eta := duration(t.ETA); eta != "" {
			out["eta"] = eta
		}
	}
	if d := speed(t.DLSpeed); d != "" {
		out["down"] = d
	}
	if u := speed(t.UPSpeed); u != "" {
		out["up"] = u
	}
	if c := date(t.CompletionOn); c != "" {
		out["completed"] = c
	}
	if st := duration(t.SeedingTime); st != "" {
		out["seeding_time"] = st
	}
	if t.LastActivity > 0 {
		out["last_activity"] = ago(t.LastActivity)
	}
	if t.Category != "" {
		out["category"] = t.Category
	}
	if tags := splitTags(t.Tags); len(tags) > 0 {
		out["tags"] = tags
	}
	switch friendlyState(t.State) {
	case stError, stMissing:
		out["hint"] = "find the reason with query qbittorrent log {\"filter\": \"<part of the name>\"}"
	case stMetadata, stStalled:
		out["hint"] = "no peers are sending data: check the trackers below and the connection in query qbittorrent status"
	}
	if props.IsPrivate != nil {
		out["private"] = *props.IsPrivate
	}
	if props.Comment != "" {
		out["comment"] = arr.Truncate(props.Comment, 200)
	}
	items := []trackerItem{}
	for _, tr := range trackers {
		// DHT, PeX and LSD appear as pseudo trackers like "** [DHT] **".
		if strings.HasPrefix(tr.URL, "** [") {
			continue
		}
		items = append(items, trackerItem{
			URL:     redactTracker(tr.URL),
			Status:  trackerStatus(tr.Status),
			Message: tr.Msg,
			Seeds:   max(tr.NumSeeds, 0),
			Peers:   max(tr.NumPeers, 0),
		})
	}
	out["trackers"] = items
	return out, nil
}

// redactTracker drops the path and query of a tracker URL: private
// trackers put the user's passkey there.
func redactTracker(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return raw
	}
	if u.Path == "" || u.Path == "/" || u.Path == "/announce" && u.RawQuery == "" {
		return u.Scheme + "://" + u.Host + u.Path
	}
	return u.Scheme + "://" + u.Host + "/…"
}

// ago formats a unix timestamp relative to now: "3h ago".
func ago(ts int64) string {
	secs := now().Unix() - ts
	if secs < 60 {
		return "just now"
	}
	if secs >= infiniteETA {
		return date(ts)
	}
	return duration(secs) + " ago"
}

// files

type filesArgs struct {
	Hash   string `json:"hash" required:"true" help:"torrent hash from query qbittorrent torrents"`
	Filter string `json:"filter" help:"text the file path must contain"`
	Limit  int    `json:"limit" default:"50"`
	Offset int    `json:"offset" default:"0"`
}

type fileItem struct {
	Index    int     `json:"index"`
	Name     string  `json:"name"`
	Size     string  `json:"size"`
	Progress float64 `json:"progress"`
	Priority string  `json:"priority"`
}

func priorityName(p int) string {
	switch {
	case p == 0:
		return "skip"
	case p == 1:
		return "normal"
	case p == 7:
		return "maximum"
	case p > 1:
		return "high"
	}
	return fmt.Sprint(p)
}

func (q *qbit) files(ctx context.Context, a filesArgs) (any, error) {
	t, err := q.one(ctx, a.Hash)
	if err != nil {
		return nil, err
	}
	var files []struct {
		Index    *int    `json:"index"`
		Name     string  `json:"name"`
		Size     int64   `json:"size"`
		Progress float64 `json:"progress"`
		Priority int     `json:"priority"`
	}
	if err := q.c.get(ctx, "/torrents/files", url.Values{"hash": {t.Hash}}, &files); err != nil {
		return nil, err
	}
	filter := strings.ToLower(a.Filter)
	items := []fileItem{}
	for i, f := range files {
		if filter != "" && !strings.Contains(strings.ToLower(f.Name), filter) {
			continue
		}
		idx := i
		if f.Index != nil {
			idx = *f.Index
		}
		items = append(items, fileItem{
			Index:    idx,
			Name:     f.Name,
			Size:     size(f.Size),
			Progress: round(f.Progress*100, 1),
			Priority: priorityName(f.Priority),
		})
	}
	return arr.Paginate(items, a.Offset, a.Limit), nil
}

// categories

func (q *qbit) categories(ctx context.Context, _ struct{}) (any, error) {
	var cats map[string]struct {
		Name     string `json:"name"`
		SavePath string `json:"savePath"`
	}
	if err := q.c.get(ctx, "/torrents/categories", nil, &cats); err != nil {
		return nil, err
	}
	var tags []string
	if err := q.c.get(ctx, "/torrents/tags", nil, &tags); err != nil {
		return nil, err
	}
	var prefs struct {
		SavePath string `json:"save_path"`
	}
	if err := q.c.get(ctx, "/app/preferences", nil, &prefs); err != nil {
		return nil, err
	}
	type category struct {
		Name     string `json:"name"`
		SavePath string `json:"save_path,omitempty"`
	}
	items := []category{}
	for name, c := range cats {
		items = append(items, category{Name: name, SavePath: c.SavePath})
	}
	slices.SortFunc(items, func(x, y category) int { return cmp.Compare(x.Name, y.Name) })
	if tags == nil {
		tags = []string{}
	}
	slices.Sort(tags)
	return map[string]any{
		"default_save_path": prefs.SavePath,
		"categories":        items,
		"tags":              tags,
	}, nil
}

// categoryNames lists the existing categories.
func (q *qbit) categoryNames(ctx context.Context) ([]string, error) {
	var cats map[string]any
	if err := q.c.get(ctx, "/torrents/categories", nil, &cats); err != nil {
		return nil, err
	}
	names := make([]string, 0, len(cats))
	for name := range cats {
		names = append(names, name)
	}
	slices.Sort(names)
	return names, nil
}

// log

type logArgs struct {
	Level  string `json:"level" default:"warning" enum:"warning,info" help:"warning: only warnings and critical messages, such as file errors. info: everything"`
	Filter string `json:"filter" help:"text the message must contain, e.g. part of a torrent name"`
	Limit  int    `json:"limit" default:"20"`
	Offset int    `json:"offset" default:"0"`
}

type logItem struct {
	Time    string `json:"time"`
	Level   string `json:"level"`
	Message string `json:"message"`
}

func (q *qbit) log(ctx context.Context, a logArgs) (any, error) {
	all := strconv.FormatBool(a.Level == "info")
	query := url.Values{"normal": {all}, "info": {all}, "warning": {"true"}, "critical": {"true"}}
	var entries []struct {
		Message   string `json:"message"`
		Timestamp int64  `json:"timestamp"`
		Type      int    `json:"type"`
	}
	if err := q.c.get(ctx, "/log/main", query, &entries); err != nil {
		return nil, err
	}
	filter := strings.ToLower(a.Filter)
	items := []logItem{}
	// Newest first.
	for i := len(entries) - 1; i >= 0; i-- {
		e := entries[i]
		if filter != "" && !strings.Contains(strings.ToLower(e.Message), filter) {
			continue
		}
		level := "info"
		switch e.Type {
		case 4:
			level = "warning"
		case 8:
			level = "critical"
		}
		items = append(items, logItem{
			Time:    time.Unix(e.Timestamp, 0).UTC().Format(time.RFC3339),
			Level:   level,
			Message: arr.Truncate(e.Message, 500),
		})
	}
	return arr.Paginate(items, a.Offset, a.Limit), nil
}

// torrentSize is the size of the selected files, or "unknown" before the
// metadata is downloaded.
func torrentSize(b int64) string {
	if b <= 0 {
		return "unknown"
	}
	return size(b)
}
