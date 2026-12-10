---
title: Architecture
description: How the MCP Notify daemon, CLI, MCP server and dashboard fit together, checked against the code
icon: material/sitemap
---

# Architecture

MCP Notify watches the MCP Registry, stores every change it sees, and tells subscribers about the changes that match their filters. This page is a map of the code. Each claim here was checked against the source tree.

## Binaries

| Binary | Source | What it does |
|--------|--------|--------------|
| `mcp-notify` | `cmd/mcp-notify` | The daemon: poller, REST API, digest scheduler and optional metrics server in one process |
| `mcp-notify-cli` | `cmd/mcp-notify-cli` | A cobra CLI that calls the REST API through `pkg/client` |
| `mcp-notify-mcp` | `cmd/mcp-notify-mcp` | A stdio MCP server with four read-only tools: `search_servers`, `get_server`, `list_servers`, `get_stats`. It talks to the registry directly (`MCP_WATCH_REGISTRY_URL` overrides the URL) and does not need the daemon |

The dashboard in `web/dashboard` is a separate React app that calls the daemon's REST API.

## Inside the daemon

`cmd/mcp-notify/main.go` loads configuration, opens PostgreSQL, optionally opens Redis, builds the pieces below and runs them in one `errgroup`. If any component returns an error the whole process shuts down.

```mermaid
graph LR
    R[MCP Registry] -->|ListServers| P[Poller]
    P --> D[Diff engine]
    D -->|changes| DB[(PostgreSQL)]
    D -->|filtered per subscription| N[Dispatcher]
    N --> S[Senders]
    S --> C[Discord, Slack, email, webhook, Telegram, Teams]
    U[Users, CLI, dashboard] -->|REST| A[API server]
    A --> DB
    A -->|POST /subscriptions/id/test| N
    SCH[Digest scheduler] --> DB
```

| Package | Responsibility |
|---------|----------------|
| `internal/registry` | HTTP client for the registry, with cursor pagination |
| `internal/poller` | Poll loop, snapshot handling, fan-out to subscriptions |
| `internal/diff` | Snapshot hashing, comparison, and subscription filter matching |
| `internal/subscription` | Subscription manager used by the API and the poller |
| `internal/notifier` | The dispatcher and one sender per channel type |
| `internal/api` | chi router, handlers and middleware |
| `internal/scheduler` | Cron jobs for digests and snapshot cleanup |
| `internal/db` | PostgreSQL and Redis access, plus the SQL migrations |
| `internal/config` | Viper-based configuration with the `MCP_WATCH_` environment prefix |
| `internal/telemetry` | OpenTelemetry setup and the optional Prometheus metrics server |
| `pkg/types`, `pkg/client` | Public types and the Go client |

## Authentication

There are no user accounts. Creating a subscription returns an API key (`mcpw_` followed by 64 hex characters) exactly once. The database stores only its SHA-256 hash and the last four characters. Send the key as `Authorization: Bearer`, `X-API-Key` or `?api_key=`. A key unlocks its own subscription and nothing else, which is why `GET /api/v1/subscriptions` returns only the caller's subscription.

## What is deliberately simple

- The poller keeps the previous snapshot in memory. After a restart the first poll is a new baseline, so changes that happened while the daemon was down are not announced.
- Redis is optional. The daemon connects when `redis.url` is set and continues without it if the connection fails. The router's rate limit is an in-process per-IP limiter (100 requests per minute) and does not use Redis.
- The daemon applies its goose migration files on startup. See [Database Schema](database.md).

## Read next

- [System Design](system-design.md): the poll cycle and the request path step by step
- [Database Schema](database.md): the tables and how they are created
- [Notification Flow](notifications.md): dispatching, delivery tracking and the pieces that are not wired in yet
