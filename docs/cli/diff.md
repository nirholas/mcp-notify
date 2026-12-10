---
title: diff
description: Compare registry snapshots or save one to a file
---

# mcp-notify-cli diff

Compute the difference between two registry snapshots. This command replaces the `snapshot` command that older docs described. There is no `snapshot` command.

```bash
mcp-notify-cli diff [flags]
```

## Flags

| Flag | Description |
|------|-------------|
| `--from <file>` | Snapshot file to start from |
| `--to <file>` | Snapshot file to end at. When omitted, the current registry state is fetched |
| `--save-snapshot <file>` | Fetch the registry, write a snapshot to this file as JSON, and exit |

Both `--from` and `--to` must be paths to snapshot files. The help text mentions timestamps, but the code only reads files and fails with `file not found ... (timestamp-based lookups require API support)` for anything else.

## Examples

```bash
# Save today's state
mcp-notify-cli diff --save-snapshot today.json

# Later, compare it with the registry as it is now
mcp-notify-cli diff --from today.json

# Compare two saved snapshots as JSON
mcp-notify-cli diff --from old.json --to new.json -o json
```
