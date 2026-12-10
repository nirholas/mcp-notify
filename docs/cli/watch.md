---
title: watch
description: Watch the MCP Registry for changes in real time
---

# mcp-notify-cli watch

Poll the registry on an interval and print changes as they appear. It reads the registry directly and does not need the daemon.

```bash
mcp-notify-cli watch [flags]
```

## Flags

| Flag | Description | Default |
|------|-------------|---------|
| `--filter <list>` | Comma-separated keywords. A change is shown if its server name or description contains any of them (case-insensitive) | none |
| `--namespace <pattern>` | Only show servers in this namespace (`io.github.acme` matches `io.github.acme/...`; `*` is a wildcard, for example `io.github.*`) | none |
| `--interval <duration>` | Polling interval. Same duration syntax as `changes --since`. The minimum is 30 seconds | `1m` |

## Behaviour

- On start it fetches the whole registry, prints `Initial state: N servers`, and uses that as the baseline.
- Each tick it fetches the registry again, compares it with the previous snapshot, and prints `[HH:MM:SS] Detected N change(s):` followed by the changes in the selected output format.
- A fetch error prints `Poll error: ...` to stderr and the loop continues.
- Press `Ctrl+C` to stop.

## Examples

```bash
# Everything, every minute
mcp-notify-cli watch

# Only changes that mention defi or ethereum
mcp-notify-cli watch --filter "defi,ethereum"

# One namespace, every five minutes
mcp-notify-cli watch --namespace "io.github.*" --interval 5m
```
