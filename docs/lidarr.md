# Lidarr

arr4agents connects to [Lidarr](https://lidarr.audio) so your agent can search for artists and albums, add them to your library, check downloads and clean up. It uses the Lidarr API v1.

Lidarr manages music by artist: to download an album, its artist must be in the library. Artists and albums are identified by their [MusicBrainz](https://musicbrainz.org) id, which arr4agents calls `mbid`.

## Setup

You need two things from Lidarr:

- **URL**: where arr4agents can reach Lidarr, e.g. `http://lidarr:8686` or `http://192.168.1.10:8686`. If you set a URL base in Lidarr (Settings > General > Host), include it: `http://192.168.1.10:8686/lidarr`. Both `http://` and `https://` work.
- **API key**: in Lidarr, Settings > General > Security > API Key.

Add them to `config.toml`:

```toml
[lidarr]
url = "http://lidarr:8686"
api_key = "your-lidarr-api-key"
read_only = false   # true to only let agents look
timeout = "30s"     # per request to Lidarr
```

Or use environment variables:

| Variable | Default | Description |
|----------|---------|-------------|
| `ARR4AGENTS_LIDARR_URL` | | Lidarr URL, including the URL base if you use one |
| `ARR4AGENTS_LIDARR_API_KEY` | | Lidarr API key |
| `ARR4AGENTS_LIDARR_READ_ONLY` | `false` | Disable the actions that change Lidarr |
| `ARR4AGENTS_LIDARR_TIMEOUT` | `30s` | Timeout of each request to Lidarr |

At startup, arr4agents checks that Lidarr is reachable and logs a warning if it isn't. It starts anyway, so Lidarr can come up later.

### Read-only mode

With `read_only = true`, the `do` actions below are disabled: agents can look at your library, albums, queue and calendar, but can't add, remove, search or change anything. If every service is read-only, the `do` tool disappears entirely, and the auth token becomes optional.

## Actions

Agents find these with `help lidarr`, which lists every action with its arguments. You don't need to memorize them: this is a reference for what your agent can do.

### Query (read-only)

| Action | What it does | Arguments |
|--------|--------------|-----------|
| `status` | Lidarr version and health warnings (indexers, download clients, disk space) | |
| `lookup` | Search for artists or albums by name to find their `mbid`, including ones not in the library yet. Shows whether each one is already in the library | `term` (required). `type`: `artist` or `album` (default `artist`). Album results include the artist and its `artist_mbid`. `limit` (10) |
| `library` | List artists in the library | `filter`: text the name must contain. `status`: `all`, `missing` or `unmonitored` (default `all`). `sort`: `name`, `added` or `size`. `limit` (20), `offset` |
| `artist` | Details of one library artist: profiles, track counts and any download in progress | `id` (library id) or `mbid` |
| `albums` | List the albums of a library artist, newest first | `id` (required). `status`: `all`, `missing`, `downloaded` or `unmonitored`. `limit` (50), `offset` |
| `wanted` | Monitored albums that were released but aren't fully downloaded, across all monitored artists, newest first | `limit` (20), `offset` |
| `queue` | Downloads in progress, with progress, status and errors | `limit` (20), `offset` |
| `calendar` | Albums releasing soon for library artists | `start` (`YYYY-MM-DD`, default today), `days` (30, up to 365), `unmonitored` (false) |
| `options` | Quality and metadata profiles, root folders (with free space), tags and monitor options, as used by `add` | |

Track counts look like `"tracks": "8/10"`: 8 downloaded out of 10 wanted, where wanted means the tracks of monitored albums. `total_tracks` counts every track, monitored or not.

Lists are paginated, up to 100 items per page.

### Do (changes Lidarr)

| Action | What it does | Arguments |
|--------|--------------|-----------|
| `add` | Add an artist to the library and, by default, search for their monitored albums | `mbid` (required, from `lookup`). `monitor`: `all`, `future`, `missing`, `existing`, `first`, `latest` or `none` (default `all`). `quality_profile`, `metadata_profile` and `root_folder`: names from `options`, default the root folder's defaults. `tags`: existing tag labels. `search` (true) |
| `remove` | Remove an artist from the library | `id` (required). `delete_files` (false): also delete the files from disk. `exclude` (false): stop import lists from adding it again |
| `search` | Ask Lidarr to search your indexers for an artist's monitored albums, or some albums | `id` (artist) or `album_ids` |
| `monitor` | Monitor or unmonitor an artist or some albums. Lidarr doesn't download or upgrade unmonitored albums | `id` (artist) or `album_ids`, plus `monitored` (required) |

The metadata profile decides which release types Lidarr tracks: albums, singles, EPs, live recordings and so on.

To get a single album, the agent adds the artist with `"monitor": "none"`, then monitors and searches only that album. The `add-music` guide walks it through this. Lidarr loads an artist's albums in the background after adding, so they show up in `albums` after a minute.

Files are only deleted when `delete_files` is `true`, and the agent is told to set it only when you explicitly ask.

## Guides

Guides are short recipes for tasks that take several steps. Agents read them with `help lidarr <guide>`.

| Guide | Use it to |
|-------|-----------|
| `add-music` | Add an artist with all their albums, only new releases, or just one album |
| `missing-albums` | Find out why albums aren't downloading and fix it |
| `remove-artist` | Stop downloading an artist or some albums, or remove an artist keeping or deleting files |

## Examples

Things you can ask your agent:

- "Add Scott Joplin to Lidarr."
- "Get me Maple Leaf Rag by Scott Joplin, just that one." The agent adds the artist without monitoring anything, then monitors and searches only that release.
- "Add Ludwig van Beethoven in lossless." The agent checks `options` for the exact profile name.
- "Which albums am I missing?"
- "Any new releases this month from my artists?"
- "Why hasn't the Mozart album I added downloaded?"
- "Stop downloading new Mozart albums, but keep what I have."

Here's roughly what an agent does for "Get me Maple Leaf Rag by Scott Joplin":

```text
query lidarr lookup  {"term": "Maple Leaf Rag", "type": "album"}  -> artist Scott Joplin, artist_mbid aec8a328-...
do    lidarr add     {"mbid": "aec8a328-...", "monitor": "none"}   -> added, nothing monitored
query lidarr albums  {"id": 1}                                     -> Maple Leaf Rag, id 31
do    lidarr monitor {"album_ids": [31], "monitored": true}
do    lidarr monitor {"id": 1, "monitored": true}
do    lidarr search  {"album_ids": [31]}                           -> search started
```

## Permissions in your MCP client

Reads and writes are separate tools, so you can let your MCP client run `query` freely and ask you before every `do`. In Claude Code, for example, allow `mcp__arr4agents__query` and `mcp__arr4agents__help` and leave `mcp__arr4agents__do` to prompt.

## Troubleshooting

| Error | What to check |
|-------|---------------|
| `unauthorized: check the API key` | The API key is wrong, or was regenerated in Lidarr |
| Connection refused or timeout | The URL, and that the arr4agents container can reach Lidarr on that network. Use the host IP rather than `localhost` from inside a container |
| `404` on every call | A missing or wrong URL base in the URL |
| An album isn't in `albums` | Lidarr may still be loading the artist, or the metadata profile excludes that release type |
| Albums never download | The artist must be monitored too. Ask the agent to run the `missing-albums` guide, or check `query lidarr status` for health warnings |

arr4agents never includes your API key in logs or tool results.
