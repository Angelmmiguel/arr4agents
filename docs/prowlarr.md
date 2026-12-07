# Prowlarr

arr4agents connects to [Prowlarr](https://prowlarr.com) so your agent can check your indexers, find out why searches fail, and search the indexers by hand. It uses the Prowlarr API v1.

Prowlarr manages indexers, not a media library. For media in Radarr, Sonarr or Lidarr, their own `search` actions are usually better: they pick a release that matches your quality profile and import it when it finishes. Prowlarr's `search` and `grab` are for picking a release yourself.

## Setup

You need two things from Prowlarr:

- **URL**: where arr4agents can reach Prowlarr, e.g. `http://prowlarr:9696` or `http://192.168.1.10:9696`. If you set a URL base in Prowlarr (Settings > General > Host), include it: `http://192.168.1.10:9696/prowlarr`. Both `http://` and `https://` work.
- **API key**: in Prowlarr, Settings > General > Security > API Key.

Add them to `config.toml`:

```toml
[prowlarr]
url = "http://prowlarr:9696"
api_key = "your-prowlarr-api-key"
read_only = false   # true to only let agents look
timeout = "30s"     # per request to Prowlarr
```

Searches query every indexer and can take a while. If they time out, raise `timeout`, e.g. to `"60s"`.

Or use environment variables:

| Variable | Default | Description |
|----------|---------|-------------|
| `ARR4AGENTS_PROWLARR_URL` | | Prowlarr URL, including the URL base if you use one |
| `ARR4AGENTS_PROWLARR_API_KEY` | | Prowlarr API key |
| `ARR4AGENTS_PROWLARR_READ_ONLY` | `false` | Disable the actions that change Prowlarr |
| `ARR4AGENTS_PROWLARR_TIMEOUT` | `30s` | Timeout of each request to Prowlarr |

At startup, arr4agents checks that Prowlarr is reachable and logs a warning if it isn't. It starts anyway, so Prowlarr can come up later.

### Read-only mode

With `read_only = true`, the `do` actions below are disabled: agents can list, test and search your indexers, but can't send releases to your download client or change indexers. If every service is read-only, the `do` tool disappears entirely, and the auth token becomes optional.

## Actions

Agents find these with `help prowlarr`, which lists every action with its arguments. You don't need to memorize them: this is a reference for what your agent can do.

### Query (read-only)

| Action | What it does | Arguments |
|--------|--------------|-----------|
| `status` | Prowlarr version and health warnings | |
| `indexers` | List the indexers: enabled or not, protocol, privacy, priority, tags, and until when a failing one is paused | |
| `stats` | Queries, grabs, failures and average response time per indexer | |
| `test` | Test indexers and report the ones that fail, with their error | `ids`: indexer ids, default every enabled indexer |
| `applications` | The apps Prowlarr syncs its indexers to, like Radarr or Sonarr, with their sync level | |
| `search` | Search the indexers for releases | `term` (required). `type`: `search`, `movie`, `tvsearch`, `music` or `book` (default `search`). `categories`: Newznab ids, e.g. `2000` movies, `5000` TV, `3000` audio, `7000` books. `indexer_ids`: default all enabled. `sort`: `seeders`, `size` or `age` (default `seeders`). `limit` (20), `offset` |

`test` only checks the indexers and doesn't change them, so it's a `query` and still works in read-only mode.

Each search result has a `guid` and `indexer_id`, which `grab` needs, plus title, size, age in days, seeders and leechers (torrents) or grabs (usenet).

### Do (changes Prowlarr)

| Action | What it does | Arguments |
|--------|--------------|-----------|
| `grab` | Send a release from `search` to your download client | `guid` (required), `indexer_id` (required) |
| `enable` | Enable or disable an indexer | `id` (required), `enabled` (required) |
| `sync` | Push the indexers to the connected apps now, instead of waiting for the next sync | |

A grabbed release goes to the download client configured in Prowlarr. Radarr, Sonarr or Lidarr only import it if it lands in their download client category, so a manual grab may need a manual import in their UI.

Search results expire after a while. If `grab` says the release wasn't found, the agent searches again.

## Guides

Guides are short recipes for tasks that take several steps. Agents read them with `help prowlarr <guide>`.

| Guide | Use it to |
|-------|-----------|
| `manual-search` | Search the indexers by hand and send a release to the download client |
| `indexer-problems` | Find and fix failing indexers when searches return nothing |

The Sonarr and Lidarr guides for missing downloads also point to `query prowlarr indexers` when Prowlarr is configured.

## Examples

Things you can ask your agent:

- "Are all my indexers working?"
- "Why do my searches return nothing?"
- "Which indexer is the slowest?"
- "Disable the indexers that keep failing."
- "Search for Nosferatu 1922 and show me the options."
- "Grab the restored version of Nosferatu with the most seeders."
- "Sync my indexers to Radarr and Sonarr."

Here's roughly what an agent does for "Search for Nosferatu 1922 and grab the best one":

```text
query prowlarr search {"term": "Nosferatu 1922", "type": "movie"}  -> 65 results, sorted by seeders
do    prowlarr grab   {"guid": "https://...", "indexer_id": 1}     -> sent to the download client
```

## Permissions in your MCP client

Reads and writes are separate tools, so you can let your MCP client run `query` freely and ask you before every `do`. In Claude Code, for example, allow `mcp__arr4agents__query` and `mcp__arr4agents__help` and leave `mcp__arr4agents__do` to prompt.

## Troubleshooting

| Error | What to check |
|-------|---------------|
| `unauthorized: check the API key` | The API key is wrong, or was regenerated in Prowlarr |
| Connection refused or timeout | The URL, and that the arr4agents container can reach Prowlarr on that network. Use the host IP rather than `localhost` from inside a container |
| Searches time out | Raise `timeout`. A slow indexer slows every search: check `query prowlarr stats` |
| `Download client isn't configured yet` on `grab` | Add a download client in Prowlarr, Settings > Download Clients |
| `404` on every call | A missing or wrong URL base in the URL |

arr4agents never includes your API key in logs or tool results.
