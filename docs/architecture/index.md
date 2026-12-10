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
| `mcp-notify` | `cmd/mcp-notify` | The daemon: poller, REST API, digest scheduler and optional metrics server in one process. With several replicas, every one serves the API and one leads the background work |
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
| `internal/leader` | Leader election with a PostgreSQL advisory lock, so only one replica polls, sends digests and retries |
| `internal/db` | PostgreSQL and Redis access, plus the SQL migrations |
| `internal/config` | Viper-based configuration with the `MCP_WATCH_` environment prefix |
| `internal/telemetry` | OpenTelemetry setup and the optional Prometheus metrics server |
| `pkg/types`, `pkg/client` | Public types and the Go client |

## Authentication

There are no user accounts. Creating a subscription returns an API key (`mcpw_` followed by 64 hex characters) exactly once. The database stores only its SHA-256 hash and the last four characters. Send the key as `Authorization: Bearer`, `X-API-Key` or `?api_key=`. A key unlocks its own subscription and nothing else, which is why `GET /api/v1/subscriptions` returns only the caller's subscription.

## What is deliberately simple

- The poller diffs against the newest snapshot stored in PostgreSQL, which it reads each time it starts leading. After a restart or a take-over by another replica, changes made in between are announced once. With no stored snapshot the first poll is a new baseline and announces nothing.
- Replicas are safe for the API and not for polling, so the poller, the retry loop and the digest scheduler run only on the replica that holds a PostgreSQL advisory lock (`pg_try_advisory_lock` on a dedicated connection). See [Running several replicas](system-design.md#running-several-replicas).
- Redis is optional. The daemon connects when `redis.url` is set and continues without it if the connection fails. The router's rate limit is an in-process per-IP limiter (100 requests per minute) and does not use Redis.
- The daemon applies its goose migration files on startup. See [Database Schema](database.md).

## Read next

- [System Design](system-design.md): the poll cycle and the request path step by step
- [Database Schema](database.md): the tables and how they are created
- [Notification Flow](notifications.md): dispatching, delivery tracking and the pieces that are not wired in yet
