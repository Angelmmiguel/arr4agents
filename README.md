<p align="center">
  <img src="assets/logo.webp" alt="arr4agents logo: a robot wearing a pirate hat" width="140">
</p>

# arr4agents

The *arr stack for agents: an MCP server to manage your self-hosted media stack from your AI agents.

arr4agents is a single Go binary configured with one TOML file. It talks to your *arr services through their APIs and gives agents a small set of tools to search, inspect and manage your library.

Supports Radarr, Sonarr, Lidarr, Prowlarr and qBittorrent. Seerr is planned.

## How it works

Instead of one MCP tool per operation, arr4agents exposes three tools, so your agent's context stays small however many services you connect:

| Tool | What it does |
|------|--------------|
| `help` | Lists the configured services, their actions with their arguments, and guides for multi-step tasks |
| `query` | Runs a read-only action, like searching for a movie or listing the download queue |
| `do` | Runs an action that changes something, like adding or removing a movie |

The agent discovers what it needs step by step: `help` with `radarr` shows every Radarr action and its arguments, and then the agent calls `query` or `do`. Errors explain how to fix the call. Because reads and writes are separate tools, you can let your MCP client run `query` freely and ask you before every `do`.

See [ARCHITECTURE.md](ARCHITECTURE.md) for the design.

### Services

| Service | `query` actions | `do` actions | Guides |
|---------|-----------------|--------------|--------|
| [Radarr](docs/radarr.md) | `status`, `lookup`, `library`, `movie`, `queue`, `calendar`, `options` | `add`, `remove`, `search`, `monitor` | `add-movie`, `missing-downloads`, `remove-movie` |
| [Sonarr](docs/sonarr.md) | `status`, `lookup`, `library`, `series`, `episodes`, `wanted`, `queue`, `calendar`, `options` | `add`, `remove`, `search`, `monitor` | `add-series`, `missing-episodes`, `remove-series` |
| [Lidarr](docs/lidarr.md) | `status`, `lookup`, `library`, `artist`, `albums`, `wanted`, `queue`, `calendar`, `options` | `add`, `remove`, `search`, `monitor` | `add-music`, `missing-albums`, `remove-artist` |
| [Prowlarr](docs/prowlarr.md) | `status`, `indexers`, `stats`, `test`, `applications`, `search` | `grab`, `enable`, `sync` | `manual-search`, `indexer-problems` |
| [qBittorrent](docs/qbittorrent.md) | `status`, `torrents`, `torrent`, `files`, `categories`, `log` | `add`, `stop`, `start`, `remove`, `recheck`, `reannounce`, `category`, `tags`, `file_priority`, `speed_limits` | `stuck-downloads`, `clean-up` |

Configure only the services you use. Each service's docs cover its setup, every action and its arguments, examples and troubleshooting.

## Installation

### Docker

```sh
docker run -d --name arr4agents \
  -p 8080:8080 \
  -e ARR4AGENTS_SERVER_AUTH_TOKEN="$(openssl rand -hex 32)" \
  -e ARR4AGENTS_RADARR_URL=http://radarr:7878 \
  -e ARR4AGENTS_RADARR_API_KEY=your-radarr-api-key \
  ghcr.io/angelmmiguel/arr4agents:latest
```

Or with Docker Compose:

```yaml
services:
  arr4agents:
    image: ghcr.io/angelmmiguel/arr4agents:latest
    restart: unless-stopped
    ports:
      - "8080:8080"
    volumes:
      - ./arr4agents:/config # optional, for a config.toml
    environment:
      ARR4AGENTS_SERVER_AUTH_TOKEN: change-me # openssl rand -hex 32
      ARR4AGENTS_RADARR_URL: http://radarr:7878
      ARR4AGENTS_RADARR_API_KEY: your-radarr-api-key
```

The image runs as uid 1000. Use `--user` (or `user:` in Compose) to match the owner of your config folder, e.g. `--user 99:100` on Unraid. It includes `bash` and `nano`, so you can open a shell in the container to check or edit the config.

### Unraid

A Community Applications template is in [`unraid/arr4agents.xml`](unraid/arr4agents.xml). Until it is published, add it manually: in the Docker tab, under **Template repositories**, add `https://github.com/Angelmmiguel/arr4agents`, then **Add Container** and choose `arr4agents`.

Fill in the auth token and your Radarr URL and API key. The rest is optional, and so is the token if you set every service to read-only.

### Binary

Download a binary from the [releases page](https://github.com/Angelmmiguel/arr4agents/releases) (Linux, macOS and Windows, amd64 and arm64), or build it with Go:

```sh
go install github.com/Angelmmiguel/arr4agents/cmd/arr4agents@latest
```

## Configuration

Copy [`config.example.toml`](config.example.toml) to `config.toml` (or `/config/config.toml` in the container) and edit it:

```toml
[server]
transport = "http"         # or "stdio"
listen = "0.0.0.0:8080"
auth_token = "change-me"   # openssl rand -hex 32

[radarr]
url = "http://radarr:7878"
api_key = "your-radarr-api-key"
read_only = false
```

Every setting can also be an environment variable, `ARR4AGENTS_<SECTION>_<KEY>`, which overrides the file. You can skip the file entirely and use only environment variables.

| Variable | Default | Description |
|----------|---------|-------------|
| `ARR4AGENTS_CONFIG` | `config.toml` (`/config/config.toml` in the container) | Path of the config file. Optional |
| `ARR4AGENTS_SERVER_TRANSPORT` | `http` | `http` or `stdio` |
| `ARR4AGENTS_SERVER_LISTEN` | `0.0.0.0:8080` | Address of the HTTP server |
| `ARR4AGENTS_SERVER_AUTH_TOKEN` | | Bearer token for the HTTP transport. Required unless every service is read-only |
| `ARR4AGENTS_SERVER_LOG_LEVEL` | `info` | `debug`, `info`, `warn` or `error` |
| `ARR4AGENTS_<SERVICE>_URL` | | Service URL, `http://` or `https://`, including the URL base if you use one |
| `ARR4AGENTS_<SERVICE>_API_KEY` | | Service API key, from Settings > General |
| `ARR4AGENTS_QBITTORRENT_USERNAME` | | qBittorrent WebUI username, for versions before 5.2 without API keys |
| `ARR4AGENTS_QBITTORRENT_PASSWORD` | | qBittorrent WebUI password, with the username |
| `ARR4AGENTS_<SERVICE>_READ_ONLY` | `false` | Disable the actions that change the service |
| `ARR4AGENTS_<SERVICE>_TIMEOUT` | `30s` | Timeout of each request to the service |

`<SERVICE>` is `RADARR`, `SONARR`, `LIDARR`, `PROWLARR` or `QBITTORRENT`. A service is enabled when any of its variables is set.

Plain `http://` URLs are fine for services on your local network, which is how most *arr stacks run.

## Connecting your agent

arr4agents serves MCP over Streamable HTTP at `http://<host>:8080/mcp`. Clients must send the token in an `Authorization: Bearer <token>` header (skip the header if you run without a token).

**Claude Code:**

```sh
claude mcp add --transport http arr4agents http://<host>:8080/mcp \
  --header "Authorization: Bearer <token>"
```

**Other clients** usually take a JSON config like this:

```json
{
  "mcpServers": {
    "arr4agents": {
      "type": "http",
      "url": "http://<host>:8080/mcp",
      "headers": { "Authorization": "Bearer <token>" }
    }
  }
}
```

**stdio:** if your agent runs on the same machine, it can start the binary itself. No token is needed:

```json
{
  "mcpServers": {
    "arr4agents": {
      "command": "arr4agents",
      "args": ["--transport", "stdio", "--config", "/path/to/config.toml"]
    }
  }
}
```

## Security

- The HTTP endpoint can change your library, so it requires the auth token. Use a long random token. If every service is read-only, the token is optional, but anyone who can reach the endpoint can then browse your library.
- arr4agents serves plain HTTP. Keep it on your local network or VPN, or put a reverse proxy with TLS in front of it before exposing it.
- Set `read_only = true` for services the agent should only look at. Their `do` actions disappear.
- API keys are stored in plain text, like in the *arr apps themselves. arr4agents never includes them in logs or tool results.

Releases are signed with [cosign](https://github.com/sigstore/cosign) using GitHub's keyless signing. To verify the image:

```sh
cosign verify ghcr.io/angelmmiguel/arr4agents:<version> \
  --certificate-identity-regexp '^https://github.com/Angelmmiguel/arr4agents/.github/workflows/release.yml@refs/tags/v' \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com
```

The image also has a build provenance attestation, which you can check with the GitHub CLI:

```sh
gh attestation verify oci://ghcr.io/angelmmiguel/arr4agents:<version> --repo Angelmmiguel/arr4agents
```

To verify a binary, download `checksums.txt` and `checksums.txt.sigstore.json` from the release:

```sh
cosign verify-blob checksums.txt --bundle checksums.txt.sigstore.json \
  --certificate-identity-regexp '^https://github.com/Angelmmiguel/arr4agents/.github/workflows/release.yml@refs/tags/v' \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com
sha256sum --ignore-missing -c checksums.txt
```

## Development

```sh
nix develop          # Go, golangci-lint, goreleaser, cosign...
go test ./...
golangci-lint run
go run ./cmd/arr4agents --config config.toml
```

See [AGENTS.md](AGENTS.md) for the project conventions.

## License

[Apache 2.0](LICENSE)
