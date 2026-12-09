---
summary: Find out why a movie is not downloading and fix it
---

1. `query radarr movie {"id": <id>}` (or `{"tmdb_id": <id>}`). Check:
   - `has_file: true`: it is already downloaded. Nothing to do.
   - `monitored: false`: Radarr ignores it. Ask the user before `do radarr monitor {"id": <id>, "monitored": true}`.
   - `available: false`: not released yet according to `minimum_availability`. Radarr will search on its own once it is available.
   - `queue` present: it is downloading. Look at `progress_pct`, `state` and `messages`.
2. If it is monitored, available, without file and not in the queue, trigger a search: `do radarr search {"ids": [<id>]}`. Wait a minute and check `query radarr queue`.
3. Still nothing in the queue: no release matched the quality profile, or the indexers failed. `query radarr status` shows health warnings (indexers, download clients, disk space). Report them to the user.
4. Queue items with `health: warning` or `error` often need the user to act in the download client or Radarr UI (e.g. import failed, file not found). Report the `messages` as they are. If qBittorrent is configured, its `stuck-downloads` guide finds torrents that are stuck.

Use `query radarr library {"status": "missing"}` to list every movie in this situation.
