---
title: CLI Reference
description: Command-line reference for mcp-notify-cli, generated from the cobra command definitions
icon: material/console
---

# CLI Reference

`mcp-notify-cli` queries the MCP Registry and manages subscriptions on a running MCP Notify daemon.

## Installation

```bash
go install github.com/nirholas/mcp-notify/cmd/mcp-notify-cli@latest
```

Or build it from a clone of the repository:

```bash
go build -o mcp-notify-cli ./cmd/mcp-notify-cli
```

## Global flags

These flags work on every command.

| Flag | Description | Default |
|------|-------------|---------|
| `--config <path>` | Config file to read and write | `$HOME/.mcp-notify/config.yaml` |
| `-o`, `--output <format>` | Output format: `table`, `json` or `yaml` | `table` |
| `--no-color` | Disable colored output | `false` |
| `--version` | Print version, commit and build date | |
| `-h`, `--help` | Help for any command | |

There are no `--api-url`, `--api-key` or `--verbose` flags. The daemon address and API key come from the config file (see [config](config.md)).

## Commands

| Command | What it does | Talks to |
|---------|--------------|----------|
| [`changes`](changes.md) | Show recent registry changes | Daemon API, falls back to the registry |
| [`watch`](watch.md) | Poll the registry and print changes as they happen | Registry directly |
| [`subscribe`](subscribe.md) | Create a subscription | Daemon API |
| [`subscriptions`](subscriptions.md) | List, show, pause, resume, delete and read logs of subscriptions | Daemon API |
| [`servers`](servers.md) | List, search and show servers, and show a server's history | Registry (history: daemon API) |
| [`diff`](diff.md) | Compare two registry snapshots, or save one | Registry directly |
| [`config`](config.md) | Show, set and locate the CLI config | Local file |
| `completion <shell>` | Print a shell completion script for `bash`, `zsh`, `fish` or `powershell` | None |
| `version` | Print version, commit and build date | None |

## Which server does it talk to

- **Daemon API:** `api_endpoint` from the config file, default `http://localhost:8080`. If your daemon runs elsewhere, run `mcp-notify-cli config set api_endpoint https://your-host`.
- **Registry:** `registry_url` from the config file, default `https://registry.modelcontextprotocol.io`.

When the CLI sends a request to the daemon it adds an `X-API-Key` header with the `api_key` from the config file, if one is set. Subscription keys are per subscription, so to act on a subscription run `mcp-notify-cli config set api_key <that subscription's key>` first.

## Quick examples

```bash
# Changes in the last 24 hours
mcp-notify-cli changes --since 24h

# Watch the registry, printing changes that mention "database"
mcp-notify-cli watch --filter database --interval 2m

# Create a Discord subscription
mcp-notify-cli subscribe --name "My alerts" \
  --discord-webhook "https://discord.com/api/webhooks/<id>/<token>"

# Search the registry
mcp-notify-cli servers search filesystem

# JSON output for scripts
mcp-notify-cli changes --since 7d -o json
```

## Shell completion

```bash
# Bash
mcp-notify-cli completion bash > /etc/bash_completion.d/mcp-notify-cli

# Zsh
mcp-notify-cli completion zsh > "${fpath[1]}/_mcp-notify-cli"

# Fish
mcp-notify-cli completion fish > ~/.config/fish/completions/mcp-notify-cli.fish

# PowerShell
mcp-notify-cli completion powershell | Out-String | Invoke-Expression
```

## Known limitations

These come from reading the current source and are worth knowing before you script against the CLI:

- `subscriptions pause` and `resume` call `PATCH /api/v1/subscriptions/{id}/status`, which the daemon does not route (it serves `POST .../pause` and `POST .../resume`). Use the REST endpoints directly until the CLI is fixed.
- `subscriptions logs` calls `GET /api/v1/subscriptions/{id}/logs` and expects a `{"logs": [...]}` body. The daemon serves `GET .../notifications` and returns a bare array. Use the REST endpoint directly.
- The `--namespace` and `--keywords` flags of `changes` send query parameters the daemon ignores, so the daemon returns its newest changes unfiltered. Filter the JSON output with `jq` instead. `servers history` works: the daemon filters by server name.
- `-o` defaults to `table` on the command line, so `default_output` in the config file never takes effect. Pass `-o` explicitly.
