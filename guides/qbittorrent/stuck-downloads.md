---
summary: Find out why torrents are stuck, slow or failing, and fix it
---

1. `query qbittorrent status`. Check:
   - `connection: firewalled`: the listening port isn't reachable from the internet, so fewer peers connect. The user fixes it with port forwarding or their VPN settings.
   - `connection: disconnected`: qBittorrent has no network, often because its VPN is down. Report it.
   - `free_space`: a full disk stops every download.
   - `alternative_limits: true` or a low `download_limit`: downloads are throttled on purpose. Ask before changing them with `do qbittorrent speed_limits`.
2. `query qbittorrent torrents {"status": "errored"}` and `{"status": "stalled"}` list the torrents in trouble. With a name in mind, use `{"filter": "<part of the name>"}`.
3. `query qbittorrent torrent {"hash": "<hash>"}` for one torrent:
   - `state: error` or `missing files`: `query qbittorrent log {"filter": "<part of the name>"}` shows the reason, such as permission denied or a full disk. After the user fixes it, `do qbittorrent recheck` and `do qbittorrent start`.
   - `state: stalled` or `fetching metadata` with `seeds: 0 ... in swarm`: nobody is sharing it. Waiting rarely helps: suggest removing it and searching for another release in Radarr, Sonarr or Lidarr.
   - Trackers `not working` with a message like "unregistered torrent": the tracker deleted it. Same as above.
   - Trackers working and seeds in the swarm, but none connected: `do qbittorrent reannounce` asks the trackers for peers now.
   - `state: queued`: qBittorrent's queue limits how many torrents run at once. It starts when others finish.
   - `state: stopped`: someone stopped it. `do qbittorrent start` after asking.
4. When the torrent came from Radarr, Sonarr or Lidarr (its category is usually `radarr`, `sonarr` or `lidarr`), removing it here doesn't make the app search again. Remove it from the app's queue instead, or search again in the app after removing it here.
