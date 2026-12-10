---
title: Development Guide
description: Set up your development environment for MCP Notify
icon: material/code-braces
---

# Development Guide

Set up your local development environment.

## Prerequisites

- **Go 1.26+**: [Install Go](https://go.dev/dl/)
- **Docker**: [Install Docker](https://docs.docker.com/get-docker/)
- **Make**: Usually pre-installed on macOS/Linux

## Setup

### 1. Clone Repository

```bash
git clone https://github.com/nirholas/mcp-notify.git
cd mcp-notify
```

### 2. Install Dependencies

```bash
make deps
```

This runs `go mod download` and `go mod tidy`. `golangci-lint` is optional: `make lint` uses it when it is installed and falls back to `go vet` otherwise.

### 3. Start Services

```bash
make dev-services      # docker compose up -d postgres redis, then waits 5 seconds
```

### 4. Run the Daemon

```bash
cp config.example.yaml config.yaml
make dev               # go run ./cmd/mcp-notify/main.go --config config.yaml
```

The daemon reads `config.yaml` from the working directory (also `/app/`, `/etc/mcp-notify/` and `$HOME/.mcp-notify/`) and `MCP_WATCH_*` environment variables. It applies its database migrations on startup, so there is no separate migration step. `make dev` does not hot reload.

## Project Structure

```
.
├── api/                 # OpenAPI specification
├── cmd/                 # Application entrypoints
│   ├── mcp-notify/       # Main server
│   ├── mcp-notify-cli/   # CLI tool
│   └── mcp-notify-mcp/  # MCP server
├── internal/            # Private packages
│   ├── api/             # HTTP server
│   ├── config/          # Configuration
│   ├── db/              # Database layer
│   ├── diff/            # Diff engine
│   ├── notifier/        # Notification senders
│   ├── poller/          # Registry poller
│   ├── scheduler/       # Digest and cleanup cron jobs
│   └── subscription/    # Subscription manager
├── pkg/                 # Public packages
│   ├── client/          # Go SDK
│   └── types/           # Shared types
├── web/                 # Frontend dashboard
└── docs/                # Documentation
```

## Make Commands

Run `make help` for the full list.

| Command | Description |
|---------|-------------|
| `make build` | Build the daemon and the CLI into `./bin` |
| `make test` | `go test -v -race -short ./...` |
| `make test-coverage` | Tests with a coverage report in `coverage.html` |
| `make vet` / `make lint` / `make check` | `go vet`, `golangci-lint` (falls back to vet), or format plus both |
| `make dev-services` / `make dev-down` | Start or stop PostgreSQL and Redis in Docker |
| `make dev` | Run the daemon with `config.yaml` |
| `make docker-build` | Build the Docker image |
| `make clean` | Remove build artifacts |

The MCP server (`cmd/mcp-notify-mcp`) is not part of `make build`. Build it with `go build ./cmd/mcp-notify-mcp`.

## Configuration

Key settings for development in `config.yaml`:

```yaml
server:
  port: 8080

database:
  url: postgres://postgres:postgres@localhost:5432/mcp_notify?sslmode=disable

redis:
  url: redis://localhost:6379

log_level: debug
```

Check `docker-compose.yaml` for the credentials the local PostgreSQL container uses, and [Configuration](../getting-started/configuration.md) for every key.

## Database

The daemon applies the goose files in `internal/db/migrations` every time it starts. To start over, remove the volume:

```bash
docker compose down -v
make dev-services
```

The goose files in `internal/db/migrations` are the only description of the schema. To work with them by hand, set `DATABASE_URL` and use the Makefile (it runs `goose` at the version pinned in `go.mod`, nothing to install):

```bash
make migrate                              # apply pending files
make migrate-status                       # show what is applied
make migrate-down                         # roll back the last file
make migrate-create name=add_new_table    # next numbered file (005_add_new_table.sql) with Up and Down sections
```

See [Database Schema](../architecture/database.md) for the rules every new file has to follow.

## Testing

```bash
make test            # fast, no Docker
go test ./...        # also runs the PostgreSQL and Redis tests, which need Docker
```

See [Testing](testing.md) for what each suite covers.

## Debugging

```bash
dlv debug ./cmd/mcp-notify
```

## Documentation

```bash
pip install 'mkdocs-material[imaging]' mkdocs-minify-plugin \
  mkdocs-git-revision-date-localized-plugin mkdocs-git-committers-plugin-2
GIT_COMMITTERS_ENABLED=false mkdocs serve
```

[Docs Deployment](docs-deployment.md) has the full build and publishing steps.

## Git Workflow

Branch from `main` with a descriptive name (`fix/...`, `feat/...`, `docs/...`). Commit messages follow [Code Style](code-style.md#commit-messages). The pull request checklist is in [Pull Requests](pull-requests.md).
