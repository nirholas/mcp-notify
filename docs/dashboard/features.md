---
title: Dashboard Features
description: What each dashboard page does, read from web/dashboard/src
---

# Dashboard Features

## API key

Calls on a single subscription need that subscription's API key. Paste it on the Settings page. It is stored in your browser's `localStorage` under `mcp-watch-api-key` and sent as the `X-API-Key` header on every request. The key is shown once when you create a subscription, and the dashboard lets you copy it from there.

## Dashboard

- Statistics cards from `GET /api/v1/stats`, refreshed every minute.
- A live feed of changes, polled every 10 seconds.
- Recent changes, refreshed every 30 seconds.
- A System Status card built from the daemon's own answers, with a loading skeleton and an error state. It reads `GET /health` every 30 seconds and `GET /api/v1/stats`:
  - Daemon: running or degraded, with the daemon version.
  - Database and Registry Connection: the `checks` map of `/health` (healthy, or unreachable).
  - Last Poll: `last_poll_time` from the stats, as a relative time. It reads "Not polled yet" before the first poll and turns red with "(overdue)" when the last poll is more than three poll intervals old.
  - Poll Interval: `poll_interval_seconds` from the stats, which is your `registry.poll_interval`.
  - If `/health` does not answer, the card says the daemon's state is unknown and offers a Retry button.
- Quick action links to the other pages.

## Changes

- Time range: last hour, 24 hours, 7 days, 30 days or all time.
- Change type: all, new, updated or removed.
- Server filter, which can also be set with a `?server=` query string.

The daemon's `GET /api/v1/changes` honours `since`, `limit`, `type` and `server`, so all three filters narrow the list.

## Subscriptions

- Create and edit a subscription with a form: name, filters and notification channels.
- Pause, resume, send a test and delete from each subscription card. The test button calls `POST /api/v1/subscriptions/{id}/test`, which sends a real message through each channel. The daemon answers HTTP 200 even when a channel refused the message, so the dashboard reads the per-channel results: a failure shows a red message naming each failing channel and its error, and "delivered" is shown only when every channel accepted the message.
- Slack channels take their URL in the `slack_webhook_url` field, which is the key the daemon's Slack sender reads.
- Copy the API key when a subscription is created.

The page loads `GET /api/v1/subscriptions`, which needs the API key from Settings and returns only that key's subscription. Without a key the page shows an authentication error until you paste one.

## Servers

- Lists servers from `GET /api/v1/servers`.
- A search box that starts after two characters. It sends `GET /api/v1/servers?search=`, and the daemon asks the registry for servers whose name contains the text. It matches names only, not descriptions. The page shows a loading state while it searches and an error state when the registry cannot be reached.
- Subscribe to a server from its card.

## Settings

- API key: save and copy.
- Theme: system, light or dark (stored in `localStorage` as `mcp-watch-theme`).
- Webhook testing: sends the test through the daemon (`POST /api/v1/webhooks/test`, see [Webhooks](../api/webhooks.md#testing-webhooks)), so it exercises the same server-side path and the same blocked-target rules as real deliveries, and needs no CORS support on the target. This endpoint requires an API key, so save one on the API tab first. A receiver that answers anything other than 2xx, an unreachable host and a refused (private or loopback) target are each reported as a failure with the reason.
