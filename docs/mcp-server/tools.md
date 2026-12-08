---
title: MCP Server Tools Reference
description: Complete reference for MCP Notify tools
icon: material/tools
---

# Tools Reference

The `mcp-notify-mcp` server exposes four read-only tools. Every tool queries the
official MCP Registry live and returns one text block. All of them return one entry
per server (the latest published version).

## search_servers

Search the registry for servers whose **name** contains the query. The registry does
the matching, so a search returns in about a second.

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `query` | string | yes | Text to look for in server names |
| `limit` | integer | no | Maximum results (default 20) |

```json
{ "name": "search_servers", "arguments": { "query": "filesystem", "limit": 3 } }
```

Response (text):

```text
Found 3 servers matching 'filesystem':

**com.pulsemcp/remote-filesystem**
  MCP server for remote filesystem operations on cloud storage (Google Cloud Storage).
  Repository: https://github.com/pulsemcp/mcp-servers
...
```

---

## get_server

Get one server by its exact registry name (case sensitive, for example
`ac.compare/air-conditioners`).

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `name` | string | yes | Exact server name |

```json
{ "name": "get_server", "arguments": { "name": "ac.compare/air-conditioners" } }
```

Response (text):

```text
# ac.compare/air-conditioners

US space heaters, air purifiers, humidifiers, dehumidifiers and ACs in stock, with dated prices.

**Version:** 1.1.0
```

An unknown name returns `Server '<name>' not found in the registry`.

---

## list_servers

List servers in registry order.

| Parameter | Type | Required | Description |
|-----------|------|----------|-------------|
| `limit` | integer | no | Maximum results (default 50) |

```json
{ "name": "list_servers", "arguments": { "limit": 5 } }
```

---

## get_stats

Count the servers in the registry and how many have a description, a repository and a
version. This reads every page of the registry, so on the full registry it takes
about a minute.

No parameters. Response (JSON text): `total_servers`, `with_description`,
`with_repository`, `with_version`, `registry_url`, `last_checked`.
