package qbittorrent

import (
	"context"
	"encoding/base32"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/Angelmmiguel/arr4agents/internal/arr"
	"github.com/Angelmmiguel/arr4agents/internal/registry"
)

// add

type addArgs struct {
	URLs       []string `json:"urls" required:"true" help:"magnet links, or http(s) URLs of .torrent files"`
	Category   string   `json:"category" help:"an existing category from query qbittorrent categories. Torrents in the category of an *arr app are imported by it"`
	Tags       []string `json:"tags" help:"tags to add; new tags are created"`
	SavePath   string   `json:"save_path" help:"download folder; default: the category's, or qBittorrent's default"`
	Stopped    bool     `json:"stopped" default:"false" help:"add without starting the download"`
	Sequential bool     `json:"sequential" default:"false" help:"download pieces in order, e.g. to watch while downloading"`
}

// magnetHash extracts the info hash of a magnet link as lowercase hex.
func magnetHash(link string) string {
	u, err := url.Parse(link)
	if err != nil {
		return ""
	}
	for _, xt := range u.Query()["xt"] {
		switch {
		case strings.HasPrefix(xt, "urn:btih:"):
			h := strings.TrimPrefix(xt, "urn:btih:")
			switch len(h) {
			case 40:
				return strings.ToLower(h)
			case 32:
				if b, err := base32.StdEncoding.DecodeString(strings.ToUpper(h)); err == nil {
					return hex.EncodeToString(b)
				}
			}
		case strings.HasPrefix(xt, "urn:btmh:1220"):
			if h := strings.TrimPrefix(xt, "urn:btmh:1220"); len(h) == 64 {
				return strings.ToLower(h)
			}
		}
	}
	return ""
}

func (q *qbit) add(ctx context.Context, a addArgs) (any, error) {
	if len(a.URLs) == 0 {
		return nil, &registry.ArgsError{Msg: `arg "urls" needs at least one magnet link or URL`}
	}
	var hashes []string
	for _, u := range a.URLs {
		lower := strings.ToLower(u)
		switch {
		case strings.HasPrefix(lower, "magnet:"):
			if h := magnetHash(u); h != "" {
				hashes = append(hashes, h)
			}
		case strings.HasPrefix(lower, "http://"), strings.HasPrefix(lower, "https://"):
		default:
			return nil, &registry.ArgsError{Msg: fmt.Sprintf("%q is not a magnet link or an http(s) URL", arr.Truncate(u, 60))}
		}
	}
	if a.Category != "" {
		names, err := q.categoryNames(ctx)
		if err != nil {
			return nil, err
		}
		if !slices.Contains(names, a.Category) {
			return nil, &registry.ArgsError{Msg: fmt.Sprintf("no category %q. Categories: %s", a.Category, strings.Join(names, ", "))}
		}
	}

	stopped := strconv.FormatBool(a.Stopped)
	form := url.Values{
		"urls":    {strings.Join(a.URLs, "\n")},
		"stopped": {stopped}, // qBittorrent 5.0+
		"paused":  {stopped}, // before 5.0
	}
	if a.Category != "" {
		form.Set("category", a.Category)
	}
	if len(a.Tags) > 0 {
		form.Set("tags", strings.Join(a.Tags, ","))
	}
	if a.SavePath != "" {
		form.Set("savepath", a.SavePath)
	}
	if a.Sequential {
		form.Set("sequentialDownload", "true")
	}
	const rejected = "qBittorrent rejected the torrents: they are already in the list, or a link is invalid. Check with query qbittorrent torrents"
	var text string
	if err := q.c.post(ctx, "/torrents/add", form, &text); err != nil {
		if e := (*arr.Error)(nil); errors.As(err, &e) && (e.Status == 409 || e.Status == 415) {
			return nil, errors.New(rejected)
		}
		return nil, err
	}
	if text == "Fails." {
		return nil, errors.New(rejected)
	}

	out := map[string]any{}
	// qBittorrent 5.2+ answers with the hashes of the added torrents. Older
	// versions answer "Ok.", so the hashes come from the magnet links.
	var res struct {
		AddedTorrentIDs []string `json:"added_torrent_ids"`
		SuccessCount    int      `json:"success_count"`
		FailureCount    int      `json:"failure_count"`
		PendingCount    int      `json:"pending_count"`
	}
	if json.Unmarshal([]byte(text), &res) == nil && res.SuccessCount+res.FailureCount+res.PendingCount > 0 {
		out["added"] = res.SuccessCount
		if res.FailureCount > 0 {
			out["failed"] = res.FailureCount
		}
		if res.PendingCount > 0 {
			out["pending"] = res.PendingCount
		}
		if len(res.AddedTorrentIDs) > 0 {
			hashes = res.AddedTorrentIDs
		}
	} else {
		out["added"] = len(a.URLs)
	}
	if len(hashes) > 0 {
		out["hashes"] = hashes
	}
	out["note"] = "magnet links show as fetching metadata until peers send it. Check progress with query qbittorrent torrents"
	return out, nil
}

// stop, start

type hashesArgs struct {
	Hashes []string `json:"hashes" help:"torrent hashes from query qbittorrent torrents"`
	All    bool     `json:"all" default:"false" help:"every torrent instead of hashes"`
}

func (a hashesArgs) value() (string, error) {
	if a.All {
		if len(a.Hashes) > 0 {
			return "", &registry.ArgsError{Msg: `use "hashes" or "all", not both`}
		}
		return "all", nil
	}
	hashes, err := checkHashes("hashes", a.Hashes)
	if err != nil {
		return "", err
	}
	return strings.Join(hashes, "|"), nil
}

// postCompat calls path, or old on qBittorrent versions before 5.0, which
// answer 404 to the new name.
func (q *qbit) postCompat(ctx context.Context, path, old string, form url.Values) error {
	err := q.c.post(ctx, path, form, nil)
	if arr.IsNotFound(err) {
		err = q.c.post(ctx, old, form, nil)
	}
	return err
}

func (q *qbit) stop(ctx context.Context, a hashesArgs) (any, error) {
	h, err := a.value()
	if err != nil {
		return nil, err
	}
	if err := q.postCompat(ctx, "/torrents/stop", "/torrents/pause", url.Values{"hashes": {h}}); err != nil {
		return nil, err
	}
	return map[string]any{"stopped": target(a)}, nil
}

func (q *qbit) start(ctx context.Context, a hashesArgs) (any, error) {
	h, err := a.value()
	if err != nil {
		return nil, err
	}
	if err := q.postCompat(ctx, "/torrents/start", "/torrents/resume", url.Values{"hashes": {h}}); err != nil {
		return nil, err
	}
	return map[string]any{"started": target(a)}, nil
}

func target(a hashesArgs) any {
	if a.All {
		return "all"
	}
	return len(a.Hashes)
}

// remove

type removeArgs struct {
	Hashes      []string `json:"hashes" required:"true" help:"torrent hashes from query qbittorrent torrents"`
	DeleteFiles bool     `json:"delete_files" default:"false" help:"also delete the downloaded files from disk. Only when the user explicitly asks"`
}

func (q *qbit) remove(ctx context.Context, a removeArgs) (any, error) {
	hashes, err := checkHashes("hashes", a.Hashes)
	if err != nil {
		return nil, err
	}
	form := url.Values{"hashes": {strings.Join(hashes, "|")}, "deleteFiles": {strconv.FormatBool(a.DeleteFiles)}}
	if err := q.c.post(ctx, "/torrents/delete", form, nil); err != nil {
		return nil, err
	}
	return map[string]any{"removed": len(hashes), "files_deleted": a.DeleteFiles}, nil
}

// recheck, reannounce

type someHashesArgs struct {
	Hashes []string `json:"hashes" required:"true" help:"torrent hashes from query qbittorrent torrents"`
}

func (q *qbit) recheck(ctx context.Context, a someHashesArgs) (any, error) {
	return q.simple(ctx, "/torrents/recheck", a.Hashes, "rechecking")
}

func (q *qbit) reannounce(ctx context.Context, a someHashesArgs) (any, error) {
	return q.simple(ctx, "/torrents/reannounce", a.Hashes, "reannounced")
}

func (q *qbit) simple(ctx context.Context, path string, hashes []string, key string) (any, error) {
	hashes, err := checkHashes("hashes", hashes)
	if err != nil {
		return nil, err
	}
	if err := q.c.post(ctx, path, url.Values{"hashes": {strings.Join(hashes, "|")}}, nil); err != nil {
		return nil, err
	}
	return map[string]any{key: len(hashes)}, nil
}

// category

type categoryArgs struct {
	Hashes   []string `json:"hashes" required:"true" help:"torrent hashes from query qbittorrent torrents"`
	Category string   `json:"category" required:"true" help:"an existing category from query qbittorrent categories, or \"\" to clear it"`
}

func (q *qbit) setCategory(ctx context.Context, a categoryArgs) (any, error) {
	hashes, err := checkHashes("hashes", a.Hashes)
	if err != nil {
		return nil, err
	}
	if a.Category != "" {
		names, err := q.categoryNames(ctx)
		if err != nil {
			return nil, err
		}
		if !slices.Contains(names, a.Category) {
			return nil, &registry.ArgsError{Msg: fmt.Sprintf("no category %q. Categories: %s", a.Category, strings.Join(names, ", "))}
		}
	}
	form := url.Values{"hashes": {strings.Join(hashes, "|")}, "category": {a.Category}}
	if err := q.c.post(ctx, "/torrents/setCategory", form, nil); err != nil {
		return nil, err
	}
	return map[string]any{"updated": len(hashes), "category": a.Category}, nil
}

// tags

type tagsArgs struct {
	Hashes []string `json:"hashes" required:"true" help:"torrent hashes from query qbittorrent torrents"`
	Add    []string `json:"add" help:"tags to add; new tags are created"`
	Remove []string `json:"remove" help:"tags to remove"`
}

func (q *qbit) tags(ctx context.Context, a tagsArgs) (any, error) {
	hashes, err := checkHashes("hashes", a.Hashes)
	if err != nil {
		return nil, err
	}
	if len(a.Add) == 0 && len(a.Remove) == 0 {
		return nil, &registry.ArgsError{Msg: `set "add", "remove" or both`}
	}
	h := strings.Join(hashes, "|")
	if len(a.Add) > 0 {
		if err := q.c.post(ctx, "/torrents/addTags", url.Values{"hashes": {h}, "tags": {strings.Join(a.Add, ",")}}, nil); err != nil {
			return nil, err
		}
	}
	if len(a.Remove) > 0 {
		if err := q.c.post(ctx, "/torrents/removeTags", url.Values{"hashes": {h}, "tags": {strings.Join(a.Remove, ",")}}, nil); err != nil {
			return nil, err
		}
	}
	return map[string]any{"updated": len(hashes)}, nil
}

// file_priority

type filePriorityArgs struct {
	Hash     string `json:"hash" required:"true" help:"torrent hash from query qbittorrent torrents"`
	Files    []int  `json:"files" required:"true" help:"file indexes from query qbittorrent files"`
	Priority string `json:"priority" required:"true" enum:"skip,normal,high,maximum" help:"skip: don't download these files"`
}

var priorities = map[string]string{"skip": "0", "normal": "1", "high": "6", "maximum": "7"}

func (q *qbit) filePriority(ctx context.Context, a filePriorityArgs) (any, error) {
	t, err := q.one(ctx, a.Hash)
	if err != nil {
		return nil, err
	}
	if len(a.Files) == 0 {
		return nil, &registry.ArgsError{Msg: `arg "files" needs at least one file index. Find them with query qbittorrent files`}
	}
	ids := make([]string, len(a.Files))
	for i, f := range a.Files {
		ids[i] = strconv.Itoa(f)
	}
	form := url.Values{"hash": {t.Hash}, "id": {strings.Join(ids, "|")}, "priority": {priorities[a.Priority]}}
	if err := q.c.post(ctx, "/torrents/filePrio", form, nil); err != nil {
		return nil, err
	}
	return map[string]any{"updated": len(a.Files), "priority": a.Priority}, nil
}

// speed_limits

type speedLimitsArgs struct {
	Download    int    `json:"download" default:"-1" help:"global download limit in KiB/s, 0 for unlimited; omit to keep it"`
	Upload      int    `json:"upload" default:"-1" help:"global upload limit in KiB/s, 0 for unlimited; omit to keep it"`
	Alternative string `json:"alternative" enum:"on,off" help:"switch the alternative speed limits, configured in qBittorrent, on or off; omit to keep them"`
}

func (q *qbit) speedLimits(ctx context.Context, a speedLimitsArgs) (any, error) {
	if a.Download < 0 && a.Upload < 0 && a.Alternative == "" {
		return nil, &registry.ArgsError{Msg: `set "download", "upload" or "alternative"`}
	}
	if a.Download >= 0 {
		if err := q.c.post(ctx, "/transfer/setDownloadLimit", url.Values{"limit": {strconv.Itoa(a.Download * 1024)}}, nil); err != nil {
			return nil, err
		}
	}
	if a.Upload >= 0 {
		if err := q.c.post(ctx, "/transfer/setUploadLimit", url.Values{"limit": {strconv.Itoa(a.Upload * 1024)}}, nil); err != nil {
			return nil, err
		}
	}
	if a.Alternative != "" {
		var mode string
		if err := q.c.get(ctx, "/transfer/speedLimitsMode", nil, &mode); err != nil {
			return nil, err
		}
		if (mode == "1") != (a.Alternative == "on") {
			if err := q.c.post(ctx, "/transfer/toggleSpeedLimitsMode", nil, nil); err != nil {
				return nil, err
			}
		}
	}

	var info struct {
		DLRateLimit int64 `json:"dl_rate_limit"`
		UPRateLimit int64 `json:"up_rate_limit"`
	}
	if err := q.c.get(ctx, "/transfer/info", nil, &info); err != nil {
		return nil, err
	}
	var mode string
	if err := q.c.get(ctx, "/transfer/speedLimitsMode", nil, &mode); err != nil {
		return nil, err
	}
	return map[string]any{
		"download_limit":     limit(info.DLRateLimit),
		"upload_limit":       limit(info.UPRateLimit),
		"alternative_limits": mode == "1",
	}, nil
}
