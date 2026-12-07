---
summary: Stop downloading a series, or remove it keeping or deleting its files
---

1. Find the library id: `query sonarr library {"filter": "<title>"}`. Confirm title and year with the user when there are several matches.
2. Decide what the user wants:
   - Stop new episodes but keep the series: `do sonarr monitor {"id": <id>, "monitored": false}`. This is the safest option.
   - Stop only some seasons: `do sonarr monitor {"id": <id>, "seasons": [<n>], "monitored": false}`.
   - Remove it from Sonarr and keep the files on disk: `do sonarr remove {"id": <id>}`.
   - Remove it and delete the files: `do sonarr remove {"id": <id>, "delete_files": true}`. This cannot be undone. Only do it when the user explicitly asked to delete the files.
3. If the series came from an import list and should not come back, add `"exclude": true`.
