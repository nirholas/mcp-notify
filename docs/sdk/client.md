---
title: Client
description: Constructor, options and methods of the Go client
---

# Client

## Constructor

```go
func New(baseURL string, opts ...Option) *Client
```

`baseURL` is the daemon address without a trailing slash, for example `http://localhost:8080`. Replace it with your own deployment's URL.

The default HTTP client has a 30 second timeout. The client does not retry requests.

## Options

| Option | Effect |
|--------|--------|
| `WithAPIKey(key string)` | Send `X-API-Key: key` on every request |
| `WithHTTPClient(hc *http.Client)` | Use your own HTTP client (timeouts, proxy, TLS) |

There are no `WithMaxRetries` or `WithRetryDelay` options.

## Methods

Every method takes a `context.Context` first and returns an error. Requests send `Accept: application/json`.

### Servers

| Method | Request | Returns |
|--------|---------|---------|
| `ListServers(ctx)` | `GET /api/v1/servers` | `*ListServersResponse` |
| `SearchServers(ctx, query)` | `GET /api/v1/servers/search?q=` (not served by the daemon, see [known mismatches](index.md#known-mismatches-with-the-daemon)) | `*ListServersResponse` |
| `GetServer(ctx, name)` | `GET /api/v1/servers/{name}` | `*Server` |

### Changes

| Method | Request | Returns |
|--------|---------|---------|
| `ListChanges(ctx, params)` | `GET /api/v1/changes` with `since`, `server`, `type` and `limit` | `*ListChangesResponse` |
| `GetChange(ctx, id)` | `GET /api/v1/changes/{id}` | `*Change` |

`params` may be `nil`. `Since` is sent as RFC 3339, `Limit` only when greater than zero. The daemon defaults to the last 24 hours and 100 results, with a maximum of 500.

### Stats

| Method | Request | Returns |
|--------|---------|---------|
| `GetStats(ctx)` | `GET /api/v1/stats` | `*Stats` |

### Subscriptions

| Method | Request | Returns |
|--------|---------|---------|
| `CreateSubscription(ctx, req)` | `POST /api/v1/subscriptions` | `*CreateSubscriptionResponse` (includes `APIKey`) |
| `ListSubscriptions(ctx)` | `GET /api/v1/subscriptions` (needs the key, returns only that key's subscription) | `*ListSubscriptionsResponse` |
| `GetSubscription(ctx, id)` | `GET /api/v1/subscriptions/{id}` | `*Subscription` |
| `UpdateSubscription(ctx, id, req)` | `PUT /api/v1/subscriptions/{id}` | `*Subscription` |
| `DeleteSubscription(ctx, id)` | `DELETE /api/v1/subscriptions/{id}` | `error` |
| `PauseSubscription(ctx, id)` | `POST /api/v1/subscriptions/{id}/pause` | `*Subscription` |
| `ResumeSubscription(ctx, id)` | `POST /api/v1/subscriptions/{id}/resume` | `*Subscription` |
| `TestSubscription(ctx, id)` | `POST /api/v1/subscriptions/{id}/test`. Sends a real message through each channel. The error names every channel that failed | `error` |

`id` is the subscription UUID and is path-escaped for you. Calls on a single subscription need `WithAPIKey` with that subscription's key.

The client has no methods for `GET /api/v1/servers/{name}/changes`, `GET /api/v1/subscriptions/{id}/notifications`, the feeds or `POST /api/v1/webhooks/test`. Call those with `net/http`, see the [REST API](../api/index.md).

## Errors

Any HTTP status of 400 or above returns a `*client.Error`:

```go
type Error struct {
    StatusCode int
    Message    string
}
```

`Message` is the `error` field of the JSON body when present, otherwise the raw body. `Error()` formats as `API error <status>: <message>`. Network failures and context cancellation are returned as the underlying `error`.

```go
var apiErr *client.Error
if errors.As(err, &apiErr) && apiErr.StatusCode == http.StatusNotFound {
    // subscription or server does not exist
}
```
