---
summary: Find the right movie and add it to the library
---

1. `query radarr lookup {"term": "<title>"}`. Results include `tmdb_id`, `year` and `in_library`.
   - Several movies often share a title. Pick the one whose year matches what the user asked for. If it is still ambiguous, ask the user and show title, year and a short overview.
   - If `in_library` is true, the movie is already there. Do not add it again: inspect it with `query radarr movie {"id": <id>}`.
2. Only if the user asked for a specific quality, folder or tag: `query radarr options` to get the exact names. Otherwise skip it, `add` uses the first profile and root folder.
3. `do radarr add {"tmdb_id": <id>}`. By default it monitors the movie and starts searching for a download (`"search": true`).
4. Tell the user what was added (title and year). Downloads take a while: check progress later with `query radarr queue`, or the `missing-downloads` guide if nothing shows up.

Unreleased movies can be added too. Radarr downloads them once they reach `minimum_availability` (default `released`).
