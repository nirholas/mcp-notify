---
title: Code Style
description: Formatting, naming, error handling and commit conventions for MCP Notify
icon: material/format-paint
---

# Code Style

## Formatting

Go code is formatted with `gofmt`. Format only the files you change, because some existing files are not gofmt-clean and a repository-wide `make fmt` would bury your diff in unrelated changes:

```bash
gofmt -s -l $(git diff --name-only --diff-filter=AM -- '*.go')   # lists files that need formatting
gofmt -s -w path/to/file.go
```

`make vet` runs `go vet ./...`. `make lint` runs `golangci-lint` when it is installed and falls back to `go vet` when it is not. The repository has no `golangci-lint` configuration file, so it runs with its defaults.

## Layout

- Application code lives in `internal/`. Code other programs may import lives in `pkg/` (`pkg/types`, `pkg/client`).
- One package per concern, as listed in [Architecture](../architecture/index.md). A new notification channel is a new package under `internal/notifier/<name>` with a `Sender`, registered in `NewDispatcher`.
- Entry points are `cmd/mcp-notify`, `cmd/mcp-notify-cli` and `cmd/mcp-notify-mcp`.

## Conventions the code already follows

- **Logging** uses `github.com/rs/zerolog/log` with structured fields: `log.Error().Err(err).Str("server", name).Msg("...")`.
- **Errors** are wrapped with `fmt.Errorf("what failed: %w", err)` and compared with `errors.Is`. A sentinel such as `notifier.ErrNoSender` is the right shape when callers need to branch.
- **Context** is the first parameter of anything that does I/O, and the request context is passed down from HTTP handlers.
- **HTTP handlers** answer errors with `writeError(w, status, message, detail)`, which sends JSON. Do not call `http.Error` in new handler code.
- **Authenticated handlers** read the subscription with `subscriptionFromRequest`. Never use `r.Context().Value("subscription")`: the middleware stores it under a typed key, so a string lookup silently returns nil.
- **Naming** follows Go norms: exported identifiers carry a doc comment that starts with the identifier's name.
- **Configuration** is a field on the structs in `internal/config` with a `mapstructure` tag, a default in `setDefaults`, and a line in `config.example.yaml`. A key that no code reads should not be added.

## Commit messages

The repository uses [Conventional Commits](https://www.conventionalcommits.org/): `type(scope): what changed and why a reader would care`. Types in use are `feat`, `fix`, `docs`, `test`, `refactor` and `chore`.

```
fix(api): stop keyed subscription routes panicking on a context key mismatch
docs(cli): list the real subscriptions subcommands
test(notifier): cover TestChannel with a failing receiver
```

Keep one topic per commit, and describe the change rather than the act of committing.

## Documentation

If you change behavior, update the page that describes it in the same pull request. Docs under `docs/` are built with MkDocs, so every page you add must appear in the `nav` of `mkdocs.yml` and every link must resolve. See [Docs Deployment](docs-deployment.md).
