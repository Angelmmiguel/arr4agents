# Radarr

arr4agents connects to [Radarr](https://radarr.video) so your agent can search for movies, add them to your library, check downloads and clean up. It uses the Radarr API v3, which Radarr v3 and newer support.

## Setup

You need two things from Radarr:

- **URL**: where arr4agents can reach Radarr, e.g. `http://radarr:7878` or `http://192.168.1.10:7878`. If you set a URL base in Radarr (Settings > General > Host), include it: `http://192.168.1.10:7878/radarr`. Both `http://` and `https://` work.
- **API key**: in Radarr, Settings > General > Security > API Key.

Add them to `config.toml`:

```toml
[radarr]
url = "http://radarr:7878"
api_key = "your-radarr-api-key"
read_only = false   # true to only let agents look
timeout = "30s"     # per request to Radarr
```

Or use environment variables:

| Variable | Default | Description |
|----------|---------|-------------|
| `ARR4AGENTS_RADARR_URL` | | Radarr URL, including the URL base if you use one |
| `ARR4AGENTS_RADARR_API_KEY` | | Radarr API key |
| `ARR4AGENTS_RADARR_READ_ONLY` | `false` | Disable the actions that change Radarr |
| `ARR4AGENTS_RADARR_TIMEOUT` | `30s` | Timeout of each request to Radarr |

At startup, arr4agents checks that Radarr is reachable and logs a warning if it isn't. It starts anyway, so Radarr can come up later.

### Read-only mode

With `read_only = true`, the `do` actions below are disabled: agents can look at your library, queue and calendar, but can't add, remove, search or change anything. If every service is read-only, the `do` tool disappears entirely, and the auth token becomes optional.

## Actions

Agents find these with `help radarr`, which lists every action with its arguments. You don't need to memorize them: this is a reference for what your agent can do.

### Query (read-only)

| Action | What it does | Arguments |
|--------|--------------|-----------|
| `status` | Radarr version and health warnings (indexers, download clients, disk space) | |
| `lookup` | Search for movies by title to find their `tmdb_id`, including movies not in the library yet. Shows whether each one is already in the library | `term` (required): a title, or `tmdb:<id>` / `imdb:<tt id>`. `limit` (10) |
| `library` | List movies in the library | `filter`: text the title must contain. `status`: `all`, `missing`, `downloaded`, `unmonitored` or `upcoming` (default `all`). `sort`: `title`, `added`, `year` or `size`. `limit` (20), `offset` |
| `movie` | Details of one library movie, including its file and any download in progress | `id` (library id) or `tmdb_id` |
| `queue` | Downloads in progress, with progress, status and errors | `limit` (20), `offset` |
| `calendar` | Upcoming cinema, digital and physical releases of library movies | `start` (`YYYY-MM-DD`, default today), `days` (30, up to 365), `unmonitored` (false) |
| `options` | Quality profiles, root folders (with free space), tags and availability values, as used by `add` | |

In `library`, `missing` means monitored and released but without a file, and `upcoming` means not released yet. Lists are paginated, up to 100 items per page.

### Do (changes Radarr)

| Action | What it does | Arguments |
|--------|--------------|-----------|
| `add` | Add a movie to the library and, by default, search for a download | `tmdb_id` (required, from `lookup`). `quality_profile` and `root_folder`: names from `options`, default the first one. `minimum_availability`: `announced`, `inCinemas` or `released` (default `released`). `monitored` (true). `tags`: existing tag labels. `search` (true) |
| `remove` | Remove a movie from the library | `id` (required). `delete_files` (false): also delete the files from disk. `exclude` (false): stop import lists from adding it again |
| `search` | Ask Radarr to search your indexers for downloads of library movies | `ids` (required): list of library ids |
| `monitor` | Monitor or unmonitor a movie. Radarr doesn't download or upgrade unmonitored movies | `id` (required), `monitored` (required) |

Files are only deleted when `delete_files` is `true`, and the agent is told to set it only when you explicitly ask.

## Guides

Guides are short recipes for tasks that take several steps. Agents read them with `help radarr <guide>`.

| Guide | Use it to |
|-------|-----------|
| `add-movie` | Find the right movie, telling apart movies that share a title, and add it |
| `missing-downloads` | Find out why a movie isn't downloading and fix it |
| `remove-movie` | Remove a movie, choosing between unmonitoring it, keeping the files or deleting them |

## Examples

Things you can ask your agent:

- "Add A Trip to the Moon to Radarr."
- "Add Nosferatu, the 1922 one, in 4K." The agent picks the right year among the remakes and checks `options` for the exact profile name.
- "What's downloading right now?"
- "Why hasn't The Cabinet of Dr. Caligari downloaded yet?"
- "Which movies are still missing?"
- "What movies come out this month?"
- "Stop Radarr from upgrading The Great Train Robbery, but keep the file."
- "Remove The Lost World from Radarr and delete the files."

Here's roughly what an agent does for "Add Nosferatu, the 1922 one":

```text
query radarr lookup {"term": "Nosferatu"}   -> several movies: 1922 (tmdb_id 653), 1979, 2024...
do    radarr add    {"tmdb_id": 653}        -> added, monitored, searching
```

## Permissions in your MCP client

Reads and writes are separate tools, so you can let your MCP client run `query` freely and ask you before every `do`. In Claude Code, for example, allow `mcp__arr4agents__query` and `mcp__arr4agents__help` and leave `mcp__arr4agents__do` to prompt.

## Troubleshooting

| Error | What to check |
|-------|---------------|
| `unauthorized: check the API key` | The API key is wrong, or was regenerated in Radarr |
| Connection refused or timeout | The URL, and that the arr4agents container can reach Radarr on that network. Use the host IP rather than `localhost` from inside a container |
| `404` on every call | A missing or wrong URL base in the URL |
| Added movies never download | Ask the agent to run the `missing-downloads` guide, or check `query radarr status` for health warnings |

arr4agents never includes your API key in logs or tool results.
