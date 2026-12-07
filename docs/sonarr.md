# Sonarr

arr4agents connects to [Sonarr](https://sonarr.tv) so your agent can search for series, add them to your library, choose which seasons or episodes to download, check downloads and clean up. It uses the Sonarr API v3, which Sonarr v3 and v4 support.

## Setup

You need two things from Sonarr:

- **URL**: where arr4agents can reach Sonarr, e.g. `http://sonarr:8989` or `http://192.168.1.10:8989`. If you set a URL base in Sonarr (Settings > General > Host), include it: `http://192.168.1.10:8989/sonarr`. Both `http://` and `https://` work.
- **API key**: in Sonarr, Settings > General > Security > API Key.

Add them to `config.toml`:

```toml
[sonarr]
url = "http://sonarr:8989"
api_key = "your-sonarr-api-key"
read_only = false   # true to only let agents look
timeout = "30s"     # per request to Sonarr
```

Or use environment variables:

| Variable | Default | Description |
|----------|---------|-------------|
| `ARR4AGENTS_SONARR_URL` | | Sonarr URL, including the URL base if you use one |
| `ARR4AGENTS_SONARR_API_KEY` | | Sonarr API key |
| `ARR4AGENTS_SONARR_READ_ONLY` | `false` | Disable the actions that change Sonarr |
| `ARR4AGENTS_SONARR_TIMEOUT` | `30s` | Timeout of each request to Sonarr |

At startup, arr4agents checks that Sonarr is reachable and logs a warning if it isn't. It starts anyway, so Sonarr can come up later.

### Read-only mode

With `read_only = true`, the `do` actions below are disabled: agents can look at your library, episodes, queue and calendar, but can't add, remove, search or change anything. If every service is read-only, the `do` tool disappears entirely, and the auth token becomes optional.

## Actions

Agents find these with `help sonarr`, which lists every action with its arguments. You don't need to memorize them: this is a reference for what your agent can do.

### Query (read-only)

| Action | What it does | Arguments |
|--------|--------------|-----------|
| `status` | Sonarr version and health warnings (indexers, download clients, disk space) | |
| `lookup` | Search for series by title to find their `tvdb_id`, including series not in the library yet. Shows whether each one is already in the library | `term` (required): a title, or `tvdb:<id>`. `limit` (10) |
| `library` | List series in the library | `filter`: text the title must contain. `status`: `all`, `missing`, `continuing`, `ended` or `unmonitored` (default `all`). `sort`: `title`, `added`, `year` or `size`. `limit` (20), `offset` |
| `series` | Details of one library series: each season with its episode counts, and any download in progress | `id` (library id) or `tvdb_id` |
| `episodes` | List the episodes of a library series | `id` (required). `seasons`: season numbers, default all. `status`: `all`, `missing`, `downloaded` or `unmonitored`. `limit` (50), `offset` |
| `wanted` | Monitored episodes that aired but aren't downloaded, across all series, newest first | `limit` (20), `offset` |
| `queue` | Downloads in progress, with progress, status and errors | `limit` (20), `offset` |
| `calendar` | Episodes airing soon for library series | `start` (`YYYY-MM-DD`, default today), `days` (7, up to 90), `unmonitored` (false) |
| `options` | Quality profiles, root folders (with free space), tags, series types and monitor options, as used by `add` | |

Episode counts look like `"episodes": "8/10"`: 8 downloaded out of 10 wanted, where wanted means monitored episodes that already aired. `total_episodes` counts every episode, monitored or not. Season 0 holds the specials.

In `library`, `missing` means a monitored series with wanted episodes that aren't downloaded. Lists are paginated, up to 100 items per page.

### Do (changes Sonarr)

| Action | What it does | Arguments |
|--------|--------------|-----------|
| `add` | Add a series to the library and, by default, search for its monitored episodes | `tvdb_id` (required, from `lookup`). `monitor`: `all`, `future`, `missing`, `existing`, `pilot`, `firstSeason`, `lastSeason` or `none` (default `all`). `quality_profile` and `root_folder`: names from `options`, default the first one. `series_type`: `standard`, `daily` or `anime` (default `standard`). `season_folder` (true). `tags`: existing tag labels. `search` (true) |
| `remove` | Remove a series from the library | `id` (required). `delete_files` (false): also delete the files from disk. `exclude` (false): stop import lists from adding it again |
| `search` | Ask Sonarr to search your indexers for a whole series, some seasons or some episodes | `id` alone for the whole series, `id` with `seasons` for some seasons, or `episode_ids` |
| `monitor` | Monitor or unmonitor a series, some seasons or some episodes. Sonarr doesn't download or upgrade unmonitored episodes | Same targets as `search`, plus `monitored` (required) |

Changing a season's monitoring also changes all its episodes. Season searches look for season packs first.

Files are only deleted when `delete_files` is `true`, and the agent is told to set it only when you explicitly ask.

## Guides

Guides are short recipes for tasks that take several steps. Agents read them with `help sonarr <guide>`.

| Guide | Use it to |
|-------|-----------|
| `add-series` | Find the right series and add it, choosing which episodes to download |
| `missing-episodes` | Find out why episodes aren't downloading and fix it |
| `remove-series` | Stop downloading a series or some seasons, or remove it keeping or deleting its files |

## Examples

Things you can ask your agent:

- "Add Example Show to Sonarr, but only new episodes."
- "Add the first season of Sample Series in 1080p." The agent uses `"monitor": "firstSeason"` and checks `options` for the exact profile name.
- "Which episodes am I missing?"
- "Download season 3 of Example Show too."
- "What's airing this week?"
- "Why hasn't the last episode of Sample Series downloaded?"
- "Stop downloading Example Show, but keep what I have."
- "Remove Sample Series from Sonarr and delete the files."

Here's roughly what an agent does for "Download season 3 of Example Show too":

```text
query sonarr library {"filter": "example show"}                       -> id 12
do    sonarr monitor {"id": 12, "seasons": [3], "monitored": true}    -> season 3 monitored
do    sonarr search  {"id": 12, "seasons": [3]}                       -> search started
```

## Permissions in your MCP client

Reads and writes are separate tools, so you can let your MCP client run `query` freely and ask you before every `do`. In Claude Code, for example, allow `mcp__arr4agents__query` and `mcp__arr4agents__help` and leave `mcp__arr4agents__do` to prompt.

## Troubleshooting

| Error | What to check |
|-------|---------------|
| `unauthorized: check the API key` | The API key is wrong, or was regenerated in Sonarr |
| Connection refused or timeout | The URL, and that the arr4agents container can reach Sonarr on that network. Use the host IP rather than `localhost` from inside a container |
| `404` on every call | A missing or wrong URL base in the URL |
| Episodes never download | Ask the agent to run the `missing-episodes` guide, or check `query sonarr status` for health warnings |

arr4agents never includes your API key in logs or tool results.
