---
title: System Design
description: The poll cycle, change detection and API request path of MCP Notify
icon: material/graph
---

# System Design

## The poll cycle

`Poller.Run` polls once at startup and then on every tick of `registry.poll_interval`. A failed initial poll is logged and does not stop startup. One cycle does this:

1. Fetch every server from the registry with `registry.Client.ListServers`, following the pagination cursor.
2. Build a snapshot (`diff.Engine.CreateSnapshot`): a map of server name to server plus a content hash.
3. Compare with the previous in-memory snapshot.
    - No previous snapshot: record the baseline and report zero changes. The first poll never notifies.
    - Same hash: nothing changed.
    - Different hash: `Compare` produces new, updated and removed changes. Updated servers carry per-field changes and the previous and new version.
4. Save the snapshot to PostgreSQL. A failure is logged and the cycle continues.
5. Save each change to the `changes` table.
6. For every active subscription, run `diff.FilterChanges` with the subscription's filter. For every enabled channel and every surviving change, call `Dispatcher.Dispatch`. Then stamp the subscription's `last_notified`.

A scheduled job deletes snapshots older than 30 days at 03:00 UTC every day. Changes are kept.

## Filters

`diff.MatchesFilter` decides whether a change reaches a subscription. A subscription filter can limit by change type, exact server names, namespace patterns, keywords and package registry types. A change must satisfy every filter field that is set. A keyword matches the server name or description, case-insensitively. A namespace pattern is `*`, `prefix/*`, `prefix*` or an exact name. The user-facing syntax is in [Filter Strategies](../guides/filter-strategies.md).

## The API request path

`internal/api/server.go` builds a chi router. Every request passes through request id, real IP, request logging, panic recovery, response compression, a 30 second timeout, CORS and a per-IP limit of 100 requests per minute. Routes then split in three:

| Group | Routes | Auth |
|-------|--------|------|
| Public | `/health`, `/ready`, `/api/v1/stats`, `/api/v1/changes`, `/api/v1/servers`, `/api/v1/feeds/*`, `POST /api/v1/subscriptions`, `POST /api/v1/webhooks/test`, `/api/docs`, `/api/openapi.yaml` | none |
| Key only | `GET /api/v1/subscriptions` | `AuthenticateAPIKey`: resolves the key to its own subscription |
| Subscription | `/api/v1/subscriptions/{id}` and its `pause`, `resume`, `test` and `notifications` routes | `AuthenticateSubscription`: the key must belong to `{id}` |

The authentication middleware stores the resolved subscription in the request context, and handlers read it back with `GetSubscriptionFromContext`. The handlers never trust the `{id}` in the URL on its own.

`POST /subscriptions/{id}/test` is the one handler that reaches into the notifier. It calls `Dispatcher.TestChannel` for each channel, which runs the real sender without writing a notification row or touching channel statistics.

## Concurrency

The poller, digest scheduler, API server and metrics server each run in their own goroutine under one `errgroup`. The dispatcher bounds concurrent deliveries with a weighted semaphore of 100. The poller delivers changes one after another within a subscription, so the semaphore matters mainly when several callers dispatch at once (for example test sends from the API).

## Configuration

Settings come from `config.yaml` (searched in `.`, `/app/`, `/etc/mcp-notify/` and `$HOME/.mcp-notify/`) and from environment variables with the `MCP_WATCH_` prefix, where dots become underscores. `DATABASE_URL` and `REDIS_URL` are accepted as plain aliases. See [Configuration](../getting-started/configuration.md).
