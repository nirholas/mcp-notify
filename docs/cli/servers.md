---
title: servers
description: List, search and inspect MCP servers
---

# mcp-notify-cli servers

Query servers from the MCP Registry.

```bash
mcp-notify-cli servers <command>
```

## Subcommands

| Command | What it does | Flags |
|---------|--------------|-------|
| `list` | List servers from the registry | `--limit <n>` (default `50`) |
| `search <query>` | Search servers by name | `--limit <n>` (default `50`) |
| `show <server-name>` | Show one server's details | none |
| `history <server-name>` | Show change history for a server | none |

`list`, `search` and `show` read the registry directly (the `registry_url` from your config), so they work without a daemon. `history` calls the daemon.

## Examples

```bash
mcp-notify-cli servers list --limit 20
mcp-notify-cli servers search filesystem
mcp-notify-cli servers show "io.github.example/my-server"
mcp-notify-cli servers history "io.github.example/my-server"
```

## Known issue

`history` requests `GET /api/v1/changes?server=<name>`. The daemon ignores the `server` parameter and returns its recent changes for every server. For one server's history call `GET /api/v1/servers/{name}/changes` (see the [servers API](../api/servers.md)).
