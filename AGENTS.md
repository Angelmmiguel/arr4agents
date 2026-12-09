# arr4agents

arr4agents is a native Go MCP server that exposes tools for managing the services in a typical *arr stack, such as Radarr, Sonarr, Lidarr, Seerr and Prowlarr, and torrent clients like qBittorrent. The *arr services expose HTTP APIs authenticated with an API key, sent in the `X-Api-Key` header. qBittorrent uses an API key as a bearer token, or a username and password.

## Philosophy

The project is meant to be self-hosted on systems like Synology, Unraid, etc. The tool must be self-contained, minimal, and easy to run and integrate.

It uses Go for that purpose, giving a single static binary configured by a single TOML file. The container is minimal, while balancing usability by including tools like bash and a text editor (nano, plus BusyBox vi).

- Prefer the standard library. Add a dependency only when it clearly pays for itself (e.g. the MCP SDK, a TOML parser).
- Built for agents: a fixed set of 3 MCP tools (`help`, `query`, `do`) with step-by-step discovery, instead of one tool per action. Responses are compact and relevant, not raw dumps of the upstream APIs.

## Scope

First version:

- **Services**: Radarr, Sonarr, Lidarr, Seerr (Overseerr/Jellyseerr) and Prowlarr, plus the qBittorrent download client. New services follow the same pattern.
- **Transports**: Streamable HTTP for the long-running container, and stdio for local use.
- **Permissions**: read actions (`query`) and write actions (`do`). Each service can be set to read-only in the TOML config, which disables its write actions.

## Development

The dev environment is a Nix flake: run `nix develop` to get Go, gopls, golangci-lint, delve, cosign, goreleaser, curl, jq and the docker client. The shell keeps the Go module and build caches in `.go/` (gitignored), sets `CGO_ENABLED=0` so the binary stays static, and loads `.env` / `.env.local` (gitignored) for local service URLs and API keys.

Flakes only see files tracked by git. Use `nix develop path:.` while `flake.nix` is untracked.

Before considering a change done:

- `gofmt` / `goimports` clean
- `go vet ./...` and `golangci-lint run` pass
- `go test ./...` passes. Test service clients against `httptest` servers, never against real instances.

### Structure

The design (tools, action registry, guides, configuration, transports) is described in [ARCHITECTURE.md](ARCHITECTURE.md). Keep it up to date when the design changes. Package layout:

- `cmd/arr4agents/`: entry point. Flags, config loading and transport selection.
- `internal/config/`: TOML loading, environment variable overrides and validation.
- `internal/registry/`: the `Action` type, args reflection (help text and validation) and dispatch.
- `internal/server/`: MCP server, the `help` / `query` / `do` tools, and HTTP authentication.
- `internal/arr/`: shared HTTP client for the upstream APIs.
- `internal/<service>/`: one package per service (`radarr`, `sonarr`, `lidarr`, `seerr`, `prowlarr`, `qbittorrent`) with its API client, result projections and actions.
- `guides/`: Markdown guides embedded in the binary, per service plus `common/`.
- `config.example.toml`: documented example configuration.
- `Dockerfile`: minimal Alpine image with bash and nano, running as a non-root user.

### Git

- Use [Conventional Commits](https://www.conventionalcommits.org/): `type(scope): description`, e.g. `feat(radarr): add movie search tool`, `fix(config): handle missing api key`. Common types: `feat`, `fix`, `docs`, `refactor`, `test`, `build`, `ci`, `chore`.
- Commit messages keep the `Co-Authored-By` trailer for the agent that made the change.
- Do not add any attribution to pull requests or issues: no `Co-Authored-By` lines, no "Generated with" footers, no mentions of AI tools.
- Do not commit or push unless explicitly asked.

### Release

Releases are automatic: pushing a `v*` tag runs `.github/workflows/release.yml`, which publishes signed binaries and the container image. Never create or push tags unless explicitly asked. Check the release config locally with `goreleaser check` and `goreleaser release --snapshot --clean --skip=sign`.

### Security

- Do security reviews using more powerful agents, such as Fable.
- Sign binaries and containers using cosign and GitHub workflows.
- Most of these systems don't encrypt secrets, so we accept storing API keys in plain text in the TOML file, or in environment variables.
- Never log API keys or passwords, or include them in tool output or error messages.
- Protect the HTTP endpoint: it can change the user's library, so it must require authentication whenever any service is writable. The token is optional only when every service is read-only.
