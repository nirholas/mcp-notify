---
title: Notification Flow
description: How a detected change becomes a delivered notification, and which delivery safeguards are wired in
icon: material/bell-ring
---

# Notification Flow

## Senders

Every channel type has a sender that implements two methods from `internal/notifier`:

```go
type Sender interface {
    Send(ctx context.Context, channel *types.Channel, change *types.Change) error
    Type() types.ChannelType
}
```

`NewDispatcher` registers senders as follows.

| Channel | Registered when |
|---------|-----------------|
| `discord` | `notifications.discord.enabled` |
| `slack` | `notifications.slack.enabled` |
| `email` | `notifications.email.enabled` (building the SMTP sender can fail startup) |
| `webhook` | `notifications.webhook.enabled` |
| `telegram` | always, 3 attempts, 2 second delay. Each channel carries its own bot token and chat id |
| `teams` | always, 3 attempts, 2 second delay. Each channel carries its own webhook URL |

Dispatching to a channel type with no registered sender fails with `no sender registered for channel type`. Each sender retries its own HTTP or SMTP call using the `retry_attempts` and `retry_delay` for its channel type.

RSS is not a sender. The RSS, Atom and JSON feeds are served by the API from the `changes` table, controlled by `notifications.rss.*` (enabled, items per feed, title, description and base URL).

## Outbound target guard

The webhook, Slack, Discord and Teams senders, and `POST /api/v1/webhooks/test`, share one HTTP client from `internal/netguard`. It refuses URLs that are not `http` or `https`, internal host names (`localhost`, single-label names, `.local`, `.internal`), and any address in a loopback, private, link-local (including `169.254.169.254`), multicast, carrier-grade NAT, documentation or other reserved range, including IPv4-mapped IPv6 forms. The address is checked at connect time, after DNS resolution, so a name that resolves to an internal address or changes its answer between lookups cannot get round the check. Redirects are followed up to three times and each hop is checked again. A refused target is not retried. Subscription create and update reject such URLs up front with 400. `notifications.allow_private_targets: true` turns the guard off for deployments that notify internal services.

## Delivery path

For each change that matches a subscription, `Dispatcher.Dispatch`:

1. Takes a slot in a weighted semaphore (100 at a time).
2. Looks up the sender for the channel type.
3. Inserts a `notifications` row with status `pending`.
4. Calls `Send`.
5. Updates the row to `sent` (with `sent_at`) or `failed` (with the error and an attempt count).
6. Updates the channel's success or failure counters and last error.

Records written in steps 3, 5 and 6 are best effort. A database error there is logged and does not change the result of the send.

## Test sends

`POST /api/v1/subscriptions/{id}/test` calls `Dispatcher.TestChannel` for each channel of the subscription, with a 15 second timeout per request. `TestChannel` builds a sample change for `test/mcp-server` and calls the sender directly. It writes no `notifications` row, does not touch channel statistics, and works even when the database is unreachable. The response lists one result per channel with `success` and, on failure, the sender's error. A channel whose type has no registered sender reports that as its error.

## Digest scheduler

`internal/scheduler` runs four cron jobs (UTC, with a seconds field):

| Job | Schedule |
|-----|----------|
| Hourly digest | minute 0 of every hour |
| Daily digest | 09:00 every day |
| Weekly digest | 09:00 on Sunday |
| Cleanup | 03:00 every day, deletes snapshots older than 30 days |

The digest jobs load the period's changes and walk the active subscriptions, looking for enabled email channels whose `digest` matches the job. The final step, `sendDigestEmail`, currently only logs that a digest was prepared. The email sender has a `SendDigest` method and digest templates, but the scheduler does not call it, and the poller still sends every change to a digest channel immediately. Treat `digest` as stored configuration until that is connected.

## Safeguards in the package that the daemon does not use yet

`internal/notifier/dispatcher.go` also contains these pieces, reachable by library callers but not called by the poller, the API or `main`, and without tests of their own:

- A per-channel circuit breaker (opens after 5 consecutive failures and allows traffic again after 5 minutes) behind `DispatchWithCircuitBreaker`.
- A retry queue with exponential backoff (5 seconds doubling, capped at 1 hour, 5 attempts, then the notification is marked `dead_letter`) behind `EnqueueRetry` and `ProcessRetryQueue`.
- `NotificationBatcher` and `DispatchBatch` for grouping changes.

Today a failed delivery is recorded as `failed` and logged, and the next change is a new attempt. If you need guaranteed delivery, point a [webhook](../channels/webhooks.md) at something that queues.
