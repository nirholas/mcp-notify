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
- A System Status card. Only "Last Poll" is live (`last_poll_time` from the stats). The "Registry Connection: Connected" and "Poll Interval: 5 minutes" rows are fixed text and do not reflect your daemon's real state or `registry.poll_interval`.
- Quick action links to the other pages.

## Changes

- Time range: last hour, 24 hours, 7 days, 30 days or all time.
- Change type: all, new, updated or removed.
- Server filter, which can also be set with a `?server=` query string.

The daemon's `GET /api/v1/changes` honours only `since` and `limit`. The change type and server filters are sent as query parameters but the daemon ignores them, so they do not narrow the list until the daemon supports them.

## Subscriptions

- Create and edit a subscription with a form: name, filters and notification channels.
- Pause, resume, send a test and delete from each subscription card. The test button calls `POST /api/v1/subscriptions/{id}/test`, which currently only marks channels as sent and delivers nothing.
- Copy the API key when a subscription is created.

The page loads `GET /api/v1/subscriptions`. That list is not scoped to your key, so it shows every subscription on the instance. Restrict the route at your reverse proxy if the dashboard is exposed to people you do not trust.

## Servers

- Lists servers from `GET /api/v1/servers`.
- A search box that starts after two characters. It sends `?search=`, which the daemon ignores, so results are the same unfiltered list.
- Subscribe to a server from its card.

## Settings

- API key: save and copy.
- Theme: system, light or dark (stored in `localStorage` as `mcp-watch-theme`).
- Webhook testing: posts a test JSON body from your browser straight to the URL you enter. The target must allow cross-origin requests. To test through the daemon instead, use `POST /api/v1/webhooks/test`, see [Webhooks](../api/webhooks.md#testing-webhooks).
- Email and browser notification toggles are stored in the browser only.
