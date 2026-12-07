---
summary: Add an artist, all their albums or just one album
---

Lidarr manages music by artist: to get any album, its artist must be in the library first.

1. Find the artist:
   - By name: `query lidarr lookup {"term": "<artist>"}`. Results include `mbid`, `disambiguation` and `in_library`. Several artists often share a name: use `disambiguation` and `type` to pick, or ask the user.
   - By album: `query lidarr lookup {"term": "<album>", "type": "album"}`. Each result has the `artist` and its `artist_mbid`.
   - If `in_library` is true, the artist is already there: skip to step 3.
2. Add the artist:
   - All their albums: `do lidarr add {"mbid": "<mbid>"}`. It searches for the albums right away.
   - Only new releases from now on: `do lidarr add {"mbid": "<mbid>", "monitor": "future"}`.
   - Only one album: `do lidarr add {"mbid": "<mbid>", "monitor": "none"}`, then continue with step 3.
   Only pass `quality_profile`, `metadata_profile` or `root_folder` if the user asked for them. Get the exact names with `query lidarr options`.
3. For one album: Lidarr loads the albums in the background after adding, so wait a minute. Then `query lidarr albums {"id": <artist id>}` to find the album id, `do lidarr monitor {"album_ids": [<id>], "monitored": true}` and `do lidarr search {"album_ids": [<id>]}`. If the artist is not monitored, also `do lidarr monitor {"id": <artist id>, "monitored": true}`, or Lidarr won't download the album.
4. Tell the user what was added. Check progress later with `query lidarr queue`.

The metadata profile decides which release types Lidarr tracks (albums, singles, EPs, live...). If an album is missing from `query lidarr albums`, its type may be excluded by the profile.
