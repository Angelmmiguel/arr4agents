---
summary: Stop downloading an artist or album, or remove an artist keeping or deleting files
---

1. Find the library id: `query lidarr library {"filter": "<artist>"}`. Confirm with the user when there are several matches.
2. Decide what the user wants:
   - Stop downloading some albums: `do lidarr monitor {"album_ids": [<ids>], "monitored": false}`. Find album ids with `query lidarr albums {"id": <id>}`.
   - Stop new releases but keep the artist: `do lidarr monitor {"id": <id>, "monitored": false}`. This is the safest option.
   - Remove the artist from Lidarr and keep the files on disk: `do lidarr remove {"id": <id>}`.
   - Remove the artist and delete the files: `do lidarr remove {"id": <id>, "delete_files": true}`. This cannot be undone. Only do it when the user explicitly asked to delete the files.
3. If the artist came from an import list and should not come back, add `"exclude": true`.

Lidarr can't remove a single album from the library: unmonitor it instead.
