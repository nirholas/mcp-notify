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
| `--namespace <pattern>` | Filter by namespace pattern | none |
| `--keywords <list>` | Comma-separated keywords to filter by | none |
| `--limit <n>` | Maximum number of changes to show | `50` |

## How it works

1. The CLI asks the daemon: `GET {api_endpoint}/api/v1/changes?since=<RFC3339>&limit=<n>` (it also appends `namespace` and `keywords` when set).
2. If the daemon cannot be reached, it prints `Note: Could not connect to API (...), using direct registry access.` to stderr and asks the registry for servers updated since the cutoff. In this mode every matching server is listed as `new` (created after the cutoff) or `updated`. No historical diff exists in this mode, so field-level changes are not shown.

The daemon only reads `since` and `limit`. When the daemon answers, `--namespace` and `--keywords` are not applied by the server, and the CLI does not filter the response either. The two flags take effect only in the direct-registry fallback, where the namespace pattern is matched against the start of the server name, with `*` as a wildcard, and keywords are matched case-insensitively against the name and description.

## Examples

```bash
# Last 24 hours
mcp-notify-cli changes

# Last week, as JSON
mcp-notify-cli changes --since 7d -o json

# Last two hours, at most 10
mcp-notify-cli changes --since 2h --limit 10
```
