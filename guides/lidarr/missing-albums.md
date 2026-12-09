---
summary: Find out why albums are not downloading and fix it
---

1. `query lidarr wanted` lists every monitored album that was released but is not fully downloaded, newest first. It only includes albums of monitored artists. For one artist: `query lidarr albums {"id": <id>, "status": "missing"}`.
2. Check the artist with `query lidarr artist {"id": <id>}`:
   - `monitored: false`: Lidarr ignores the artist and their albums. Ask the user before `do lidarr monitor {"id": <id>, "monitored": true}`.
   - `queue` present: it is downloading. Look at `progress_pct`, `state` and `messages`.
3. If the album is monitored and not in the queue, trigger a search: `do lidarr search {"album_ids": [<ids>]}`. Wait a minute and check `query lidarr queue`.
4. Still nothing in the queue: no release matched the quality profile, or the indexers failed. `query lidarr status` shows health warnings (indexers, download clients, disk space). If Prowlarr is configured, `query prowlarr indexers` shows failing indexers. If qBittorrent is configured, its `stuck-downloads` guide finds torrents that are stuck. Report them to the user.
5. Queue items with `health: warning` or `error` often need the user to act in the download client or Lidarr UI (e.g. the tracks didn't match the album). Report the `messages` as they are.

`tracks` in results is downloaded/wanted, where wanted counts the tracks of monitored albums. An album with `"tracks": "8/10"` is partially downloaded.
