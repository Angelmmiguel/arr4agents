---
summary: Free space and tidy the list by removing finished torrents safely
---

1. `query qbittorrent status` shows `free_space` and the torrent counts.
2. `query qbittorrent torrents {"status": "completed", "sort": "size"}` lists finished torrents, biggest first. `ratio` is uploaded divided by downloaded.
3. Before removing, check each one with the user:
   - Torrents in the category of Radarr, Sonarr or Lidarr (usually `radarr`, `sonarr`, `lidarr`) are imported by those apps. With hardlinks or copies, the library keeps its file when the torrent's files are deleted. With moves, the files are already gone from the torrent. If unsure, remove without deleting files.
   - Private trackers often require seeding for a minimum ratio or time (`seeding_time` in `query qbittorrent torrent`). Removing too early can get the user's account warned.
   - Tags like `keep` usually mean the user wants it to stay.
4. `do qbittorrent remove {"hashes": [...]}` removes them from the list and keeps the files. Add `"delete_files": true` only when the user explicitly asks to delete the files.
5. To stop uploading without removing, `do qbittorrent stop {"hashes": [...]}`.
