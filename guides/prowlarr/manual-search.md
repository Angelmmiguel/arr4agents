---
summary: Search the indexers by hand and send a release to the download client
---

Prefer the other services for media in their library: `do radarr search`, `do sonarr search` and `do lidarr search` pick a release that matches the quality profile and import it when it finishes. Use a manual search when the user asks to choose a release themselves, or when automatic searches find nothing.

1. `query prowlarr search {"term": "<title> <year>"}`. Narrow it down when there are many results:
   - `"type": "movie"`, `"tvsearch"`, `"music"` or `"book"` uses the indexers' media-aware search.
   - `"categories"`: Newznab ids, e.g. `[2000]` movies, `[5000]` TV, `[3000]` audio, `[7000]` books.
   - `"indexer_ids"`: only some indexers, from `query prowlarr indexers`.
2. Show the user the best few results: title, size, seeders or grabs, age and indexer. Results are sorted by seeders. Pick by what the user asked for (quality, size, language). Ask when unsure.
3. `do prowlarr grab {"guid": "<guid>", "indexer_id": <indexer_id>}` sends it to the download client. Results expire after a while: if grab says the release was not found, search again.
4. Tell the user it was sent. Radarr, Sonarr or Lidarr only import it if it lands in their download client category, so a manual grab may need a manual import in their UI.
