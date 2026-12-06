---
summary: Remove a movie safely, keeping or deleting its files
---

1. Find the library id: `query radarr library {"filter": "<title>"}`. Confirm title and year with the user when there are several matches.
2. Decide what the user wants:
   - Stop downloading or upgrading it, but keep it: `do radarr monitor {"id": <id>, "monitored": false}`. This is the safest option.
   - Remove it from Radarr and keep the files on disk: `do radarr remove {"id": <id>}`.
   - Remove it and delete the files: `do radarr remove {"id": <id>, "delete_files": true}`. This cannot be undone. Only do it when the user explicitly asked to delete the files.
3. If the movie came from an import list and should not come back, add `"exclude": true`.
