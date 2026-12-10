# mcp-notify Development Guidelines

> Monitor the Model Context Protocol (MCP) Registry for new, updated, and removed servers. Get real-time notifications via Discord, Slack, Email, Telegram, Microsoft Teams, Webhooks, or RSS feeds. Includes CLI, Go SDK, REST API, and MCP server for AI assistants.

## Project Overview

mcp-notify is a Go module (`github.com/nirholas/mcp-notify`, Go 1.26+). See the README for full documentation.

| Path | Contents |
|------|----------|
| `cmd/mcp-notify` | Daemon: REST API, poller, differ, notification dispatcher (needs PostgreSQL) |
| `cmd/mcp-notify-cli` | CLI; works without a database by reading the registry directly |
| `cmd/mcp-notify-mcp` | MCP server over stdio (`search_servers`, `get_server`, `list_servers`, `get_stats`) |
| `internal/`, `pkg/` | Daemon packages and the public Go client |
| `api/openapi.yaml` | REST API spec |
| `docs/`, `mkdocs.yml` | MkDocs Material site, deployed to Cloudflare Pages (see `docs/contributing/docs-deployment.md`) |
| `web/dashboard` | React dashboard (separate Vite app) |

## Commands

- Build: `go build ./...` or `make build` (writes `bin/`)
- Unit tests: `go test -short ./...` (what `make test` runs, with `-race`)
- Lint: `make lint` (uses golangci-lint when installed)
- Integration and e2e tests need Docker or a running daemon: `make test-integration`, `make test-e2e`
- Docs site: `GIT_COMMITTERS_ENABLED=false mkdocs build`

### Terminal Management

- **Always use background terminals** (`isBackground: true`) for every command so a terminal ID is returned
- **Always kill the terminal** after the command completes, whether it succeeds or fails. Never leave terminals open
- Do not reuse foreground shell sessions: stale sessions block future terminal operations in Codespaces
- In GitHub Codespaces, agent-spawned terminals may be hidden but still work. Do not assume a terminal is broken if you cannot see it
- If a terminal appears unresponsive, kill it and create a new one rather than retrying in the same terminal

## Contributing

- Follow the existing code style
- Test changes before submitting PRs
- Update documentation when adding features
- See [CONTRIBUTING.md](CONTRIBUTING.md) for full guidelines
