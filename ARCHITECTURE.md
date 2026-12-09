# Architecture

## Goals

- Let a personal agent manage a self-hosted *arr stack (Radarr, Sonarr, Lidarr, Seerr, Prowlarr, torrent clients like qBittorrent, and more in the future) through MCP.
- Keep the agent's context small: a fixed set of 3 tools, no matter how many services or actions exist. The agent discovers the rest step by step.
- One static Go binary, one TOML file, one minimal container.

## Tools

The server registers only these tools:

| Tool | Arguments | Purpose | MCP annotations |
|------|-----------|---------|-----------------|
| `help` | `service?`, `topic?` | Discover services, actions and guides | `readOnlyHint: true` |
| `query` | `service`, `action`, `args?` | Run a read-only action | `readOnlyHint: true` |
| `do` | `service`, `action`, `args?` | Run an action that changes something | `readOnlyHint: false`, `destructiveHint: true` |

Read and write actions go through separate tools so MCP clients can apply different approval policies, e.g. auto-approve `query` and ask the user before `do`.

`args` is a free-form JSON object. The client cannot validate it, so the server does (see [Validation and errors](#validation-and-errors)).

## Discovery flow

```
initialize ──► server instructions: configured services + one-line purpose each
                 │
help(radarr) ──► all actions with their full args, list of guides
                 │
help(radarr, "add-movie") ──► (optional) a guide for a multi-step task
                 │
query/do(radarr, ...) ──► compact result, or an error that explains how to fix the call
```

- The configured services are known at startup, so they go in the MCP server `instructions` and in the `help` / `query` / `do` tool descriptions. The agent does not need to call `help()` first. `help()` with no arguments still works and returns the same list.
- `help(service)` returns the service purpose, every action available for it (respecting `read_only`) with its complete signature (args, types, defaults, allowed values), and the list of guides. Everything needed to call an action is here, so the typical flow is one `help` call and then `query` / `do`.
- `help(service, topic)` returns one guide: a short recipe for a task that spans several actions (see [Guides](#guides)).

Actions and guides never share a namespace. Actions are only called through `query` / `do` and fully described in `help(service)`. Topics are only guides. The `help(service)` output labels them in separate sections, and guide names describe tasks (`add-movie`, `missing-downloads`) while action names are single verbs or nouns (`add`, `queue`). If the agent passes an action name as a topic, `help` answers with a pointer: `"add" is an action, not a guide; its usage is: do radarr add {...}`.

Example `help(radarr)` output (plain text, meant for the model):

```
radarr: movie library manager. Finds, downloads and organizes movies.

query actions:
  lookup    Search for movies to add (not in the library yet)
            args: term (string, required)
  library   List movies in the library
            args: filter (string), missing (bool), limit (int, default 20), offset (int)
  ...
do actions:
  add       Add a movie to the library and optionally search for it
            args: tmdb_id (int, required), quality_profile (string, default: first),
                  root_folder (string, default: first), search (bool, default true)
  ...
guides (read with help(radarr, "<guide>")):
  add-movie          Find the right movie and add it with the correct profile
  missing-downloads  Why a movie is not downloading and what to check
```

## Guides

Actions are single API operations. Guides explain how to combine them for a real task, much like Claude's Skills. They help with what the agent cannot infer from the action list:

- **Order of steps**: "add a movie: `query lookup` → pick the right result by year → `query options` to see profiles and root folders → `do add`".
- **Which service to use**: "if Seerr is configured, prefer `do seerr request` over adding directly to Radarr/Sonarr, so requests stay tracked and approvals apply".
- **How to interpret results**: "a movie with `has_file: false` and nothing in the queue is missing. Try `do radarr search`. If nothing is found, check `query prowlarr indexers`".
- **Pitfalls**: "`do radarr remove` keeps files unless `delete_files: true`. Only set it when the user asked to delete files".

Guides are Markdown files embedded in the binary (`embed.FS`), one directory per service plus a `common/` directory for guides that span several services. A guide can declare the services it needs in its front matter, and it is listed only when those services are configured, so the agent never reads about services it cannot use.

```markdown
---
summary: Add a movie and start downloading it
requires: [radarr]
---
1. `query radarr lookup {"term": "..."}` ...
```

## Action registry

Each action is defined once in Go. `help`, validation, `query` / `do` dispatch and `read_only` filtering are all built from the same definition, so documentation and behavior cannot drift apart.

```go
type Kind int

const (
	Read  Kind = iota // exposed through `query`
	Write             // exposed through `do`
)

type Action struct {
	Name    string
	Summary string
	Kind    Kind
	args    reflect.Type // args struct, for help and validation
	run     func(ctx context.Context, raw json.RawMessage) (any, error)
}

// NewAction binds a typed handler. The args struct is described with tags.
func NewAction[A any](name, summary string, kind Kind,
	run func(ctx context.Context, args A) (any, error)) Action
```

Arguments are plain structs with tags:

```go
type addMovieArgs struct {
	TMDBID         int    `json:"tmdb_id" required:"true" help:"TMDB id, from query lookup"`
	QualityProfile string `json:"quality_profile" help:"profile name, see query options; default: first"`
	RootFolder     string `json:"root_folder" help:"root folder path, see query options; default: first"`
	Search         *bool  `json:"search" default:"true" help:"start searching for a release after adding"`
}
```

Supported tags: `json` (name), `required`, `default`, `enum` (comma-separated allowed values), `help` (description). This small set is implemented with `reflect`, without a validation library.

Arguments use names that are meaningful to the agent (e.g. quality profile *name*, not its numeric id). The service package resolves names to ids.

A service package builds its `registry.Service` from its configuration:

```go
// package radarr
func NewService(cfg *config.Service, userAgent string) *registry.Service
```

Action handlers can return a `*registry.ArgsError` for checks the tags cannot express (e.g. "pass either id or tmdb_id"), so the agent also gets the usage.

## Validation and errors

Every call is validated before touching the upstream API:

1. The service exists and is configured.
2. The action exists for that service and matches the tool (`query` only runs `Read`, `do` only runs `Write`), and the service is not `read_only` for `Write` actions.
3. `args` decodes with unknown fields rejected. Required fields are present, enums match, and types are correct.

Errors are written so the agent can fix the call without another `help` call. They include what went wrong and the usage of the action:

```
error: radarr add: missing required arg "tmdb_id"
usage: do radarr add {"tmdb_id": int, "quality_profile"?: string, "root_folder"?: string, ...}
```

Unknown names get suggestions and the list of valid ones (`unknown action "lokup" for radarr, did you mean "lookup"? query actions: status, lookup, ...`), and a wrong tool gets redirected (`radarr "add" must be called with the do tool, not query`). Errors from the service explain the next step when possible, e.g. `unknown quality_profile "4K". Available: Any, HD-1080p`.

Upstream errors (HTTP status, *arr validation messages) are passed through in a short form, never with the API key or full request headers.

Errors are returned as MCP tool results with `isError: true`, not as protocol errors, so the model sees them.

## Results

The upstream APIs return large objects (a single Radarr movie is several KB). Every action returns a **projection**: a small Go struct with only the fields an agent needs, serialized as compact JSON.

- Lists are paginated: `limit` (default 20, max 100) and `offset`. Results include `total` and, when there is more, `next_offset`.
- Long text fields (overviews, logs) are truncated.
- Optional `fields` / `detail` args can be added for actions where agents need more, instead of growing the default output.

## Services

Radarr, Sonarr, Lidarr, Prowlarr and qBittorrent are implemented. Seerr is planned, and its action names are a proposal.

| Service | `query` | `do` |
|---------|---------|------|
| Radarr | `status`, `lookup`, `library`, `movie`, `queue`, `calendar`, `options` | `add`, `remove`, `search`, `monitor` |
| Sonarr | `status`, `lookup`, `library`, `series`, `episodes`, `wanted`, `queue`, `calendar`, `options` | `add`, `remove`, `search`, `monitor` |
| Lidarr | `status`, `lookup`, `library`, `artist`, `albums`, `wanted`, `queue`, `calendar`, `options` | `add`, `remove`, `search`, `monitor` |
| Seerr | `status`, `search`, `requests`, `request` | `request`, `approve`, `decline` |
| Prowlarr | `status`, `indexers`, `stats`, `test`, `applications`, `search` | `grab`, `enable`, `sync` |
| qBittorrent | `status`, `torrents`, `torrent`, `files`, `categories`, `log` | `add`, `stop`, `start`, `remove`, `recheck`, `reannounce`, `category`, `tags`, `file_priority`, `speed_limits` |

- `status` returns version and health warnings for every service.
- `options` returns the quality profiles, root folders and tags needed by `add` (Radarr, Sonarr, Lidarr).
- `search` in Radarr/Sonarr asks the service to search indexers for a release. Finding titles to add is `lookup`.
- Sonarr `search` and `monitor` act on a whole series, some `seasons`, or some `episode_ids`. `wanted` lists aired episodes that are monitored but missing, across all series.
- Lidarr manages music by artist. Artists are identified by their MusicBrainz id (`mbid`). `search` and `monitor` act on an artist or some `album_ids`.
- Prowlarr manages indexers instead of a library. Its `search` queries the indexers directly and `grab` sends a release to the download client. `test` only checks indexers, so it is a `query`.
- qBittorrent is the download client, not an *arr app. Torrents are identified by their info hash. Its states are simplified (`downloading`, `stalled`, `seeding`, `completed`, `stopped`, `error`...), and its `log` explains errors the torrent list doesn't. Endpoints renamed in qBittorrent 5.0 (`stop`/`start`, formerly `pause`/`resume`) fall back to the old names. Tracker URLs are shown without their path, which holds the passkey of private trackers.

Upstream APIs: Radarr and Sonarr `/api/v3`, Lidarr and Prowlarr `/api/v1`, Seerr `/api/v1`. All authenticate with the `X-Api-Key` header. qBittorrent uses `/api/v2` with form-encoded requests, and authenticates with an API key as a bearer token (5.2+), or a username and password that open a cookie session, renewed when it expires. Without credentials, it relies on qBittorrent skipping authentication for whitelisted subnets.

## Configuration

A single TOML file, path given with `--config` or `ARR4AGENTS_CONFIG` (default `./config.toml`, `/config/config.toml` in the container). The file is optional unless passed with `--config`, so a container can be configured with environment variables only. Unknown keys are rejected, to catch typos. Only configured services are enabled. `--transport` overrides `server.transport`, e.g. to run the same config over stdio.

```toml
[server]
transport = "http"           # "http" or "stdio"
listen = "0.0.0.0:8080"
auth_token = "change-me"     # required for http unless every service is read_only. Clients send "Authorization: Bearer <token>"
log_level = "info"

[radarr]
url = "http://radarr:7878"   # http or https, may include a URL base
api_key = "..."
read_only = false
timeout = "30s"

[sonarr]
url = "http://sonarr:8989"
api_key = "..."

[lidarr]
url = "http://lidarr:8686"
api_key = "..."

[seerr]
url = "http://seerr:5055"
api_key = "..."

[prowlarr]
url = "http://prowlarr:9696"
api_key = "..."
read_only = true

[qbittorrent]
url = "http://qbittorrent:8080"
api_key = "..."            # 5.2+. Older versions: username and password instead
```

Every value can be overridden by an environment variable: `ARR4AGENTS_<SECTION>_<KEY>`, e.g. `ARR4AGENTS_RADARR_API_KEY`. A service can be configured only through env vars (`ARR4AGENTS_RADARR_URL` + `ARR4AGENTS_RADARR_API_KEY`).

Config is validated at startup: URLs parse, API keys are present (qBittorrent: an API key or a username and password, or none), and `auth_token` is set when using HTTP with any writable service. Failures stop the server with a clear message.

At startup the server checks each service with its status endpoint and logs a warning for those that are unreachable, but still starts. The service stays listed, and its calls return the connection error.

## Transports

- **stdio**: for local agents that spawn the binary.
- **Streamable HTTP**: for the container, on `/mcp`, in stateless mode (no sessions kept in memory). Requires the bearer token from `server.auth_token`, compared in constant time. The token is optional only when every service is read-only, since then the endpoint cannot change anything: without it the endpoint is open and the server logs a warning at startup. Cross-origin browser requests are rejected (`http.CrossOriginProtection`), and the SDK's DNS rebinding protection for localhost stays enabled. `/healthz` is unauthenticated, for container health checks. The server speaks plain HTTP: put a reverse proxy in front for TLS when exposing it beyond the local network.

## Upstream HTTP client

One shared client in `internal/arr`, used by the *arr services. qBittorrent has its own small client in its package, since its API differs (form-encoded requests, text responses, cookie sessions), and reuses the error type and limits:

- Base URL + API path, `X-Api-Key` header, `User-Agent: arr4agents/<version>`.
- Timeouts per request (default 30s) and a response size limit.
- Maps HTTP errors to short messages and redacts the API key from any URL or error.

## Package layout

```
cmd/arr4agents/       entry point: flags, config, transport
internal/config/      TOML loading, env overrides, validation
internal/registry/    Action type, args reflection (help text + validation), dispatch
internal/server/      MCP server, the help/query/do tools, instructions, HTTP auth
internal/arr/         shared upstream HTTP client and the endpoints every *arr app has
internal/radarr/      client, projections, actions
internal/sonarr/      client, projections, actions
internal/lidarr/      client, projections, actions
internal/seerr/
internal/prowlarr/    client, projections, actions
internal/qbittorrent/ client, projections, actions
guides/               embedded Markdown guides (per service + common/)
config.example.toml
Dockerfile
```

## Dependencies

- `github.com/modelcontextprotocol/go-sdk`: official MCP SDK (stdio and Streamable HTTP).
- `github.com/BurntSushi/toml`: TOML parser.

Nothing else. Logging uses `log/slog`, HTTP uses `net/http`, and tests use `httptest`.

## Container and release

- Multi-stage build. The final image is Alpine with `bash`, `nano` (BusyBox `vi` is also available), `ca-certificates` and `tzdata`, running as a non-root user (uid 1000, overridable with `--user`), with `/config` as a volume and a `/healthz` healthcheck.
- CI (`.github/workflows/ci.yml`) runs on every push to `main` and on pull requests: vet, tests with the race detector, golangci-lint, `goreleaser check`, and a multi-arch image build without pushing.
- Releases (`.github/workflows/release.yml`) run only when a `v*` tag is pushed:
  - GoReleaser builds binaries for linux, macOS and Windows on amd64 and arm64, and publishes them in a GitHub release. The checksums file is signed with cosign (keyless, GitHub OIDC), which covers every archive.
  - The image is built for linux/amd64 and linux/arm64 (common NAS CPUs), pushed to `ghcr.io/angelmmiguel/arr4agents` with an SBOM and a GitHub build provenance attestation, and signed by digest with cosign. BuildKit provenance and build records are disabled: they embed the GitHub event payload (commit authors and emails).
- Actions are pinned to commit SHAs.

## Testing

- `registry`: args reflection, validation and error messages.
- Each service: actions tested against an `httptest` server with canned *arr responses, checking projections and the requests sent. Field names follow the service's published OpenAPI spec.
- `server`: end-to-end over an in-memory MCP transport: `help` output, routing between `query` and `do`, `read_only` handling.

