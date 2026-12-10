---
title: Notification Flow
description: How a detected change becomes a delivered notification, how failures are retried, and how digests are sent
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

For each change that matches a subscription, the poller calls `Dispatcher.Dispatch` once per enabled channel. Email channels set to `hourly`, `daily` or `weekly` are skipped here and served by the [digest scheduler](#digest-scheduler). `Dispatch`:

1. Looks up the sender for the channel type. A type with no sender fails at once with `no sender registered for channel type` and writes no record.
2. Asks the channel's circuit breaker for a slot (see [Circuit breaker](#circuit-breaker)).
3. Takes a slot in a weighted semaphore (100 at a time) and calls `Send`.
4. Writes one `notifications` row with the outcome: `sent` (with `sent_at`), `pending` with a `next_retry` time, `failed` or `dead_letter`.
5. Updates the channel's success or failure counters and last error.

Records written in steps 4 and 5 are best effort. A database error there is logged and does not change the result of the send.

## Retries

The retry queue is the `notifications` table, so it survives a restart. A send that fails with an error that could succeed later is stored as `pending` with `attempts` and `next_retry`. A loop in the daemon looks for due rows every 5 seconds, reloads the channel and the change, and sends again.

- The wait after failed send number *n* is the base delay doubled *n - 1* times: 5s, 10s, 20s, 40s, 80s with the defaults, capped at one hour.
- After the first send and `max_retries` retries (5 by default) the row becomes `dead_letter` and is not tried again. The row keeps the last error.
- Errors that retrying cannot fix mark the row `failed` at once: a target the [outbound guard](#outbound-target-guard) refuses, a channel type with no sender, and a retry for a channel that was deleted or disabled in the meantime.
- Each sender also retries its own HTTP or SMTP call (`retry_attempts`, `retry_delay`) inside one send. Those retries count as one attempt here.
- A single daemon is assumed. Two daemons on one database would both pick up the same due rows.

The settings live under `notifications.delivery`:

| Key | Default | Meaning |
|-----|---------|---------|
| `max_retries` | `5` | Retries after the first send before `dead_letter` |
| `retry_base_delay` | `5s` | Wait before the first retry, doubled for each later one |
| `circuit_threshold` | `5` | Consecutive failures that pause a channel |
| `circuit_timeout` | `5m` | How long a paused channel waits before one probe |

## Circuit breaker

Each channel has a breaker in memory. After `circuit_threshold` consecutive failed sends it opens. While it is open the daemon does not call the channel: a new notification is stored as `pending` with `next_retry` set to the moment the breaker would let a probe through, and it uses no attempt. After `circuit_timeout` one probe delivery goes out. A success closes the breaker and a failure opens it again for another `circuit_timeout`. Failures that are not about the channel's health (a refused target, a missing sender) do not count. Breaker state is not saved, so a restart closes every breaker. The digest scheduler uses the same breaker as immediate sends.

## Test sends

`POST /api/v1/subscriptions/{id}/test` calls `Dispatcher.TestChannel` for each channel of the subscription, with a 15 second timeout per request. `TestChannel` builds a sample change for `test/mcp-server` and calls the sender directly. It writes no `notifications` row, does not touch channel statistics, and works even when the database is unreachable. The response lists one result per channel with `success` and, on failure, the sender's error. A channel whose type has no registered sender reports that as its error.

## Digest scheduler

`internal/scheduler` runs four cron jobs (UTC, with a seconds field):

| Job | Schedule | Looks back |
|-----|----------|------------|
| Hourly digest | minute 0 of every hour | 1 hour |
| Daily digest | 09:00 every day | 24 hours |
| Weekly digest | 09:00 on Sunday | 7 days |
| Cleanup | 03:00 every day, deletes snapshots older than 30 days | |

A digest job loads the changes detected in its window and walks the active subscriptions. For each enabled email channel whose `digest` matches the job it keeps the changes that match the subscription's filters (the same matching the immediate path uses) and sends one email through `Dispatcher.SendDigest`. A channel with no matching change gets no email. A failed digest is logged with the address and subscription, and the other channels are still tried.

Things to know:

- The windows are fixed. A digest that falls due while the daemon is stopped is not sent afterwards, and changes older than the window are not carried into the next one.
- A run reads at most 5000 changes and logs a warning when it hits that cap.
- A failed digest is not retried by the retry queue. The email sender retries the SMTP call itself using `notifications.email.retry_attempts`.
- `digest` must be `immediate`, `hourly`, `daily` or `weekly`. Create and update reject other values with 400.
