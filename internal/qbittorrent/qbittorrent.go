// Package qbittorrent implements the qBittorrent actions.
package qbittorrent

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/Angelmmiguel/arr4agents/internal/config"
	"github.com/Angelmmiguel/arr4agents/internal/registry"
)

// Name of the service.
const Name = "qbittorrent"

// now is replaced in tests.
var now = time.Now

type qbit struct {
	c *client
}

// NewService creates the qBittorrent service from its configuration.
func NewService(cfg *config.Service, userAgent string) *registry.Service {
	q := &qbit{c: newClient(cfg.URL, cfg.APIKey, cfg.Username, cfg.Password, userAgent, cfg.Timeout)}
	return &registry.Service{
		Name:     Name,
		Summary:  "torrent client: downloads the torrents sent by Radarr, Sonarr, Lidarr and Prowlarr, and seeds them",
		ReadOnly: cfg.ReadOnly,
		Check: func(ctx context.Context) error {
			return q.c.get(ctx, "/app/version", nil, new(string))
		},
		Actions: []registry.Action{
			registry.NewAction("status", "Version, connection, speeds, speed limits, free disk space and torrent counts", registry.Read, q.status),
			registry.NewAction("torrents", "List torrents with their state and progress, with filters", registry.Read, q.torrents),
			registry.NewAction("torrent", "Details of one torrent: paths, ratio, peers and trackers with their errors", registry.Read, q.torrent),
			registry.NewAction("files", "Files of a torrent, with their progress and download priority", registry.Read, q.files),
			registry.NewAction("categories", "Categories with their save paths, and tags", registry.Read, q.categories),
			registry.NewAction("log", "Recent warnings and errors of qBittorrent, such as file errors of torrents", registry.Read, q.log),

			registry.NewAction("add", "Add torrents from magnet links or .torrent URLs", registry.Write, q.add),
			registry.NewAction("stop", "Stop (pause) torrents", registry.Write, q.stop),
			registry.NewAction("start", "Start (resume) stopped torrents", registry.Write, q.start),
			registry.NewAction("remove", "Remove torrents, optionally deleting their files", registry.Write, q.remove),
			registry.NewAction("recheck", "Verify the downloaded data of torrents against their hashes", registry.Write, q.recheck),
			registry.NewAction("reannounce", "Ask the trackers of torrents for more peers now", registry.Write, q.reannounce),
			registry.NewAction("category", "Set or clear the category of torrents", registry.Write, q.setCategory),
			registry.NewAction("tags", "Add or remove tags of torrents", registry.Write, q.tags),
			registry.NewAction("file_priority", "Choose which files of a torrent to download, or prioritize some", registry.Write, q.filePriority),
			registry.NewAction("speed_limits", "Set the global download and upload limits, or switch the alternative speed limits", registry.Write, q.speedLimits),
		},
	}
}

// size formats bytes for humans: "1.4 GB".
func size(b int64) string {
	const unit = 1024
	if b < unit {
		return fmt.Sprintf("%d B", b)
	}
	div, exp := int64(unit), 0
	for n := b / unit; n >= unit && exp < 4; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(b)/float64(div), "KMGTP"[exp])
}

// speed formats bytes per second, or "" when 0.
func speed(b int64) string {
	if b <= 0 {
		return ""
	}
	return size(b) + "/s"
}

// limit formats a speed limit, where 0 means unlimited.
func limit(b int64) string {
	if b <= 0 {
		return "unlimited"
	}
	return size(b) + "/s"
}

// infiniteETA is the ETA qBittorrent reports when there is no estimate.
const infiniteETA = 8640000

// duration formats seconds like "2h 5m", or "" when unknown.
func duration(secs int64) string {
	if secs <= 0 || secs >= infiniteETA {
		return ""
	}
	d := time.Duration(secs) * time.Second
	switch {
	case d < time.Minute:
		return fmt.Sprintf("%ds", secs)
	case d < time.Hour:
		return fmt.Sprintf("%dm", int(d.Minutes()))
	case d < 48*time.Hour && int(d.Minutes())%60 == 0:
		return fmt.Sprintf("%dh", int(d.Hours()))
	case d < 48*time.Hour:
		return fmt.Sprintf("%dh %dm", int(d.Hours()), int(d.Minutes())%60)
	default:
		return fmt.Sprintf("%dd %dh", int(d.Hours())/24, int(d.Hours())%24)
	}
}

// date formats a unix timestamp as YYYY-MM-DD, or "" when unset.
func date(ts int64) string {
	if ts <= 0 {
		return ""
	}
	return time.Unix(ts, 0).UTC().Format(time.DateOnly)
}

// splitTags splits qBittorrent's comma separated tags.
func splitTags(s string) []string {
	var out []string
	for t := range strings.SplitSeq(s, ",") {
		if t = strings.TrimSpace(t); t != "" {
			out = append(out, t)
		}
	}
	return out
}
