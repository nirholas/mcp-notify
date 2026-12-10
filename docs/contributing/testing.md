---
title: Testing
description: How the MCP Notify test suites are organized and how to run them
icon: material/test-tube
---

# Testing

## Running the tests

```bash
go test ./...                    # everything, including tests that start containers
make test                        # go test -v -race -short ./...  (skips the container tests)
make test-coverage               # writes coverage.out and coverage.html
go test ./internal/api/...       # one package while you work
go test -run TestFeeds ./internal/api/   # tests whose name matches
```

Run `go vet ./...` before you push. `make check` runs format, vet and lint together, but see [Code Style](code-style.md) before using `make fmt`.

## Where tests live

| Location | What it covers | Needs |
|----------|----------------|-------|
| `internal/**/*_test.go` | Unit tests next to the code: diff engine, registry client, senders, middleware, handlers | nothing |
| `internal/api/router_test.go` | The real chi router with an in-memory database: authentication, the keyed subscription routes, feeds and the `changes` filters | nothing |
| `internal/db/postgres_test.go`, `redis_test.go` | The database and cache code against real PostgreSQL and Redis started with testcontainers | Docker. Skipped by `-short` |
| `test/integration` | The registry client, diff engine and poller against a stand-in for the external MCP Registry (`test/mocks`) | nothing |
| `test/e2e` | The real router, subscription manager, dispatcher and PostgreSQL store started in-process by `test/helpers`: every HTTP route in `api_test.go`, and the built `mcp-notify-cli` binary driven against that API in `cli_test.go` and `cli_api_test.go`. Only the external MCP Registry is a stand-in (`helpers.StartRegistry`) | Docker and the Go toolchain. Skipped by `-short` |
| `test/consistency` | Guards drift between repository files, for example that the Dockerfile's Go version is at least the one in `go.mod` | nothing |
| `cmd/mcp-notify-mcp/main_test.go` | The MCP server's four tools over an in-memory transport | nothing |

Shared fixtures are in `test/fixtures`, the stand-in for the external registry in `test/mocks` and `test/helpers`, and container helpers in `test/helpers`.

## Writing tests

- **Fix bugs test first.** Write the failing test, run it and confirm it fails for the reason in the bug report, then fix the code. The router tests in `internal/api/router_test.go` were written this way, and they caught that every keyed subscription route used to panic.
- **Go through the router when behavior depends on middleware.** Calling a handler directly skips authentication and the request context, which is how a context-key bug stayed hidden. Use the `routerFixture` helpers in `router_test.go`.
- **Use `httptest` servers for outbound HTTP.** The sender tests and `internal/notifier/dispatcher_test.go` point a real sender at a local server and assert on what it received.
- **Use table-driven tests** for filters and parsers, as `internal/diff/engine_test.go` does.
- **Do not depend on the network.** The only tests that touch anything outside the process are the container tests, and they skip with `-short`.

## Integration tests in Docker

`make test-integration` runs `docker compose -f docker-compose.test.yaml`, but that file is not in the repository, so the target fails today. Run the container-backed tests directly instead, with Docker available:

```bash
go test ./internal/db/...
```
