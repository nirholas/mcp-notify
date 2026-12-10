---
title: changes
description: Show recent changes from the MCP Registry
---

# mcp-notify-cli changes

Show recent changes detected in the MCP Registry.

```bash
mcp-notify-cli changes [flags]
```

## Flags

| Flag | Description | Default |
|------|-------------|---------|
| `--since <duration>` | Show changes since this long ago. Accepts Go durations (`90m`, `24h`) plus `d` for days and `w` for weeks | `24h` |
| `--namespace <pattern>` | Only servers in this namespace: `io.github.acme` matches every `io.github.acme/...` server and the one named exactly that. A pattern with `*` is a glob over the whole name (`io.github.*`, `*-mcp`). `io.github.ac` is not a prefix match | none |
| `--keywords <list>` | Comma-separated keywords. A change is kept if its server name or description contains any of them (case-insensitive) | none |
| `--limit <n>` | Maximum number of changes to show | `50` |

## How it works

1. The CLI asks the daemon: `GET {api_endpoint}/api/v1/changes?since=<RFC3339>&limit=<n>` (plus `namespace` and `keywords` when set). The daemon applies the filters before the limit, so `--limit 10` returns the ten newest changes that match.
2. If the daemon cannot be reached, it prints `Note: Could not connect to API (...), using direct registry access.` to stderr and asks the registry for servers updated since the cutoff. In this mode every matching server is listed as `new` (created after the cutoff) or `updated`. No historical diff exists in this mode, so field-level changes are not shown.

The direct-registry fallback applies the same namespace and keyword rules to the servers it lists, so the flags mean the same thing in both modes.

## Examples

```bash
# Last 24 hours
mcp-notify-cli changes

# Last week, as JSON
mcp-notify-cli changes --since 7d -o json

# One namespace, or servers whose name or description mentions defi
mcp-notify-cli changes --namespace io.github.acme
mcp-notify-cli changes --keywords defi,swap

# Last two hours, at most 10
mcp-notify-cli changes --since 2h --limit 10
```
