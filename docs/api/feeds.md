---
title: Feeds
description: RSS, Atom and JSON feeds of MCP Registry changes
---

# Feeds API

Three read-only feeds list recent registry changes. They need no authentication.

```http
GET /api/v1/feeds/rss
GET /api/v1/feeds/atom
GET /api/v1/feeds/json
```

```bash
curl http://localhost:8080/api/v1/feeds/rss
```

Replace `http://localhost:8080` with the URL of your own deployment.

## Content

- Each feed holds up to 100 changes detected in the last 7 days, newest first.
- Item titles are `New: <server>`, `Updated: <server>` or `Removed: <server>`. Updated items describe the version move when both versions are known.
- Each item links to the server's page on the official registry (`registry.modelcontextprotocol.io`).
- The feeds take no query parameters. To filter, create a [subscription](subscriptions.md) with the filters you want.

## Content types

| Path | Content-Type |
|------|--------------|
| `/feeds/rss` | `application/rss+xml; charset=utf-8` |
| `/feeds/atom` | `application/atom+xml; charset=utf-8` |
| `/feeds/json` | `application/feed+json; charset=utf-8` |

Point any feed reader at the URL. The feed title, description and link are fixed in the handler: the `notifications.rss` block in `config.example.yaml` is parsed but not yet read by these endpoints.
