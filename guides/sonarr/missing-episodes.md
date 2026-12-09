---
summary: Find out why episodes are not downloading and fix it
---

1. `query sonarr wanted` lists every monitored episode that aired but has no file, newest first. For one series: `query sonarr episodes {"id": <id>, "status": "missing"}`.
2. Check the series with `query sonarr series {"id": <id>}`:
   - `monitored: false` on the series or the season: Sonarr ignores it. Ask the user before `do sonarr monitor {"id": <id>, "seasons": [<n>], "monitored": true}`.
   - `queue` present: it is downloading. Look at `progress_pct`, `state` and `messages`.
3. If the episodes are monitored and not in the queue, trigger a search:
   - A few episodes: `do sonarr search {"episode_ids": [<ids>]}`.
   - Whole seasons: `do sonarr search {"id": <id>, "seasons": [<n>]}`. Season searches look for season packs first.
   Wait a minute and check `query sonarr queue`.
4. Still nothing in the queue: no release matched the quality profile, or the indexers failed. `query sonarr status` shows health warnings (indexers, download clients, disk space). If Prowlarr is configured, `query prowlarr indexers` shows failing indexers. If qBittorrent is configured, its `stuck-downloads` guide finds torrents that are stuck. Report them to the user.
5. Queue items with `health: warning` or `error` often need the user to act in the download client or Sonarr UI (e.g. import failed). Report the `messages` as they are.

Episodes that have not aired yet are not missing: check `air_date`, or `query sonarr calendar` for upcoming episodes.
