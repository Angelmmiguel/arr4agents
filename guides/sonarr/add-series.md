---
summary: Find the right series and add it, choosing which episodes to download
---

1. `query sonarr lookup {"term": "<title>"}`. Results include `tvdb_id`, `year`, `network` and `in_library`.
   - Remakes and reboots often share a title. Pick the one whose year or network matches what the user asked for. If it is still ambiguous, ask the user and show title, year and network.
   - If `in_library` is true, the series is already there. Do not add it again: inspect it with `query sonarr series {"id": <id>}`.
2. Choose `monitor` from what the user asked for:
   - Every episode: `all` (default).
   - Only new episodes from now on: `future`.
   - Just to try it: `pilot` or `firstSeason`.
   - Only the latest season: `lastSeason`.
3. Only if the user asked for a specific quality, folder or tag: `query sonarr options` to get the exact names. Otherwise skip it, `add` uses the first profile and root folder.
4. Use `"series_type": "anime"` for anime and `"daily"` for daily shows like talk shows or news. Otherwise keep the default.
5. `do sonarr add {"tvdb_id": <id>, "monitor": "<choice>"}`. By default it starts searching for the monitored episodes that already aired (`"search": true`).
6. Tell the user what was added and which episodes are monitored. Check progress later with `query sonarr queue`.

To change what is monitored after adding, use `do sonarr monitor` with `seasons` or `episode_ids`, then `do sonarr search` for the same seasons or episodes.
