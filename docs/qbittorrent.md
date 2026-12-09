# qBittorrent

arr4agents connects to [qBittorrent](https://www.qbittorrent.org) so your agent can check your downloads, find out why a torrent is stuck, add torrents and clean up. It uses the qBittorrent WebUI API v2, available in qBittorrent 4.1 and later.

qBittorrent is the download client behind Radarr, Sonarr, Lidarr and Prowlarr: they send it torrents, usually with a category like `radarr`, and import the files when they finish. arr4agents shows the client's side: peers, trackers, speeds and errors, which the apps' `queue` doesn't explain.

## Setup

You need the WebUI enabled in qBittorrent (Tools > Options > WebUI) and:

- **URL**: where arr4agents can reach the WebUI, e.g. `http://qbittorrent:8080` or `http://192.168.1.10:8080`. Both `http://` and `https://` work.
- **Credentials**, one of:
  - **API key** (qBittorrent 5.2 and later): in Tools > Options > WebUI > API Key, click Generate. This is the recommended option.
  - **Username and password** of the WebUI, for older versions.
  - **None**, if qBittorrent skips authentication for arr4agents' network (Tools > Options > WebUI > Bypass authentication for clients in whitelisted IP subnets).

Add them to `config.toml`:

```toml
[qbittorrent]
url = "http://qbittorrent:8080"
api_key = "your-qbittorrent-api-key"
read_only = false   # true to only let agents look
timeout = "30s"     # per request to qBittorrent
```

For versions before 5.2, replace `api_key` with:

```toml
username = "admin"
password = "your-webui-password"
```

The port in the URL must be the WebUI port set in qBittorrent. If Docker maps a different port, qBittorrent's CSRF protection rejects the login with `Unauthorized`. Map the same port on both sides (e.g. `8080:8080`), or reach it through the Docker network.

Or use environment variables:

| Variable | Default | Description |
|----------|---------|-------------|
| `ARR4AGENTS_QBITTORRENT_URL` | | qBittorrent WebUI URL |
| `ARR4AGENTS_QBITTORRENT_API_KEY` | | API key, qBittorrent 5.2 and later |
| `ARR4AGENTS_QBITTORRENT_USERNAME` | | WebUI username, for older versions |
| `ARR4AGENTS_QBITTORRENT_PASSWORD` | | WebUI password, with the username |
| `ARR4AGENTS_QBITTORRENT_READ_ONLY` | `false` | Disable the actions that change qBittorrent |
| `ARR4AGENTS_QBITTORRENT_TIMEOUT` | `30s` | Timeout of each request to qBittorrent |

At startup, arr4agents checks that qBittorrent is reachable and logs a warning if it isn't. It starts anyway, so qBittorrent can come up later. With a username and password, arr4agents logs in on the first call and logs in again when the session expires.

### Read-only mode

With `read_only = true`, the `do` actions below are disabled: agents can look at your torrents, their files, trackers and the log, but can't add, stop, remove or change anything. If every service is read-only, the `do` tool disappears entirely, and the auth token becomes optional.

## Actions

Agents find these with `help qbittorrent`, which lists every action with its arguments. You don't need to memorize them: this is a reference for what your agent can do.

### Query (read-only)

| Action | What it does | Arguments |
|--------|--------------|-----------|
| `status` | Version, connection (`connected`, `firewalled` or `disconnected`), speeds, speed limits, free disk space and torrent counts by state, with warnings | |
| `torrents` | List torrents with their state, progress, speeds, ETA, ratio, seeds and peers | `filter`: text the name must contain. `status`: `all`, `downloading`, `seeding`, `completed`, `stopped`, `active`, `stalled` or `errored` (default `all`). `category`, `tag`. `sort`: `added`, `name`, `progress`, `size`, `ratio` or `speed` (default `added`, newest first). `limit` (20), `offset` |
| `torrent` | Details of one torrent: paths, sizes, ratio, seeding time, peers in the swarm and trackers with their errors, plus a hint when it's stuck | `hash` (required) |
| `files` | Files of a torrent, with their progress and download priority | `hash` (required). `filter`: text the path must contain. `limit` (50), `offset` |
| `categories` | Categories with their save paths, tags, and the default save path | |
| `log` | Recent warnings and errors, newest first, such as file errors that the torrent list doesn't explain | `level`: `warning` or `info` (default `warning`). `filter`: text the message must contain. `limit` (20), `offset` |

Torrents are identified by their `hash`, 40 characters shown in `torrents`.

States are simplified: `downloading`, `fetching metadata`, `stalled` (downloading with no peers), `queued`, `stopped`, `seeding`, `completed` (finished and stopped), `checking`, `moving`, `error` and `missing files`.

Tracker URLs are shown without their path, which holds your passkey on private trackers.

Lists are paginated, up to 100 items per page.

### Do (changes qBittorrent)

| Action | What it does | Arguments |
|--------|--------------|-----------|
| `add` | Add torrents from magnet links or `.torrent` URLs | `urls` (required). `category`: an existing one from `categories`. `tags`. `save_path`. `stopped` (false): add without starting. `sequential` (false): download in order |
| `stop` | Stop (pause) torrents | `hashes`, or `all: true` |
| `start` | Start (resume) torrents | `hashes`, or `all: true` |
| `remove` | Remove torrents from qBittorrent | `hashes` (required). `delete_files` (false): also delete the downloaded files from disk |
| `recheck` | Verify the downloaded data against the torrent's hashes, e.g. after moving files | `hashes` (required) |
| `reannounce` | Ask the trackers for more peers now | `hashes` (required) |
| `category` | Set or clear the category of torrents | `hashes` (required), `category` (required, `""` to clear) |
| `tags` | Add or remove tags | `hashes` (required), `add`, `remove` |
| `file_priority` | Skip files you don't want, or download some first | `hash` (required), `files` (required, indexes from `files`), `priority` (required): `skip`, `normal`, `high` or `maximum` |
| `speed_limits` | Set the global download and upload limits, in KiB/s (0 for unlimited), or switch the alternative speed limits on or off | `download`, `upload`, `alternative` (`on` or `off`) |

A torrent added with the category of Radarr, Sonarr or Lidarr is imported by that app when it finishes, if the app is set to watch that category.

Files are only deleted when `delete_files` is `true`, and the agent is told to set it only when you explicitly ask. Removing a torrent that Radarr, Sonarr or Lidarr is still waiting for leaves the app waiting: remove it from the app's queue instead, or search again in the app.

Works with qBittorrent 4.1 and later. Actions renamed in 5.0 (`stop` and `start`, formerly pause and resume) use the old names on older versions automatically.

## Guides

Guides are short recipes for tasks that take several steps. Agents read them with `help qbittorrent <guide>`.

| Guide | Use it to |
|-------|-----------|
| `stuck-downloads` | Find out why torrents are stuck, slow or failing, and fix it |
| `clean-up` | Free space by removing finished torrents safely, minding imports and seeding rules |

The Radarr, Sonarr and Lidarr guides for missing downloads also point to `stuck-downloads` when qBittorrent is configured.

## Examples

Things you can ask your agent:

- "What's downloading right now?"
- "Why is Nosferatu stuck at 45%?" The agent checks the torrent's peers and trackers, and the log for errors.
- "Is anything broken in qBittorrent?"
- "Pause everything until tonight." The agent stops all torrents. Starting them again later is another request.
- "Limit downloads to 5 MB/s."
- "Don't download the extras of A Trip to the Moon, just the movie."
- "Remove the finished torrents I've seeded to ratio 2, but keep the files."
- "Add this magnet link to the radarr category: magnet:?xt=urn:btih:..."

Here's roughly what an agent does for "Why is Nosferatu stuck?":

```text
query qbittorrent torrents {"filter": "nosferatu"}                  -> hash 1a2b..., state error, progress 45.6
query qbittorrent torrent  {"hash": "1a2b..."}                      -> trackers working, hint: check the log
query qbittorrent log      {"filter": "nosferatu"}                  -> File error alert ... Permission denied
```

The agent reports that qBittorrent can't write to the download folder. Once you fix the permissions, it can `recheck` and `start` the torrent.

## Permissions in your MCP client

Reads and writes are separate tools, so you can let your MCP client run `query` freely and ask you before every `do`. In Claude Code, for example, allow `mcp__arr4agents__query` and `mcp__arr4agents__help` and leave `mcp__arr4agents__do` to prompt.

## Troubleshooting

| Error | What to check |
|-------|---------------|
| `unauthorized: check the API key` | The API key is wrong, or was regenerated in qBittorrent. Only one key exists at a time |
| `login failed: check the username and password` | The credentials, and that the port in the URL matches qBittorrent's WebUI port. A different port mapped by Docker fails the login |
| `qBittorrent banned this IP after too many failed logins` | Fix the credentials, then wait for the ban to expire or restart qBittorrent |
| `unauthorized: set api_key ...` | No credentials were set and qBittorrent doesn't skip authentication for arr4agents. Set an API key, or a username and password |
| Connection refused or timeout | The URL, that the WebUI is enabled, and that the arr4agents container can reach qBittorrent on that network. Use the host IP rather than `localhost` from inside a container. If qBittorrent runs behind a VPN container, use that container's address |
| A torrent is in `error` | Ask the agent for `query qbittorrent log`: it shows the reason, like permission denied or a full disk |

arr4agents never includes your API key or password in logs or tool results.
