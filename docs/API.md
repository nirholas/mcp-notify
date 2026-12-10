# API Documentation

Complete reference for the MCP Notify REST API, as implemented in `internal/api`.

## Base URL

MCP Notify is self-hosted. The daemon listens on `0.0.0.0:8080` by default (`server.host` and `server.port` in [config.example.yaml](https://github.com/nirholas/mcp-notify/blob/main/config.example.yaml)), so the examples on this page use:

```
http://localhost:8080/api/v1
```

Replace `http://localhost:8080` with the URL of your own deployment wherever you see it. The health endpoints `/health` and `/ready` live at the server root, outside `/api/v1`.

## Authentication

There is no account system and no sign-up. Authentication works per subscription:

- `POST /subscriptions` needs no credentials. The response contains the subscription's `api_key`, shown once. Only a hash is stored.
- Every route under `/subscriptions/{id}` (get, update, delete, pause, resume, test, notifications) requires that subscription's own API key.
- All other endpoints (changes, servers, feeds, stats, `GET /subscriptions`) are open.

Send the key in any one of these (checked in this order):

```bash
curl http://localhost:8080/api/v1/subscriptions/$ID \
  -H "Authorization: Bearer $API_KEY"

curl http://localhost:8080/api/v1/subscriptions/$ID \
  -H "X-API-Key: $API_KEY"

curl "http://localhost:8080/api/v1/subscriptions/$ID?api_key=$API_KEY"
```

The query-parameter form can end up in access logs; prefer a header.

`GET /subscriptions` returns every subscription on the instance (webhook URLs and secrets are masked in channel config). If your instance is reachable from the internet, restrict that route and `POST /subscriptions` at your reverse proxy.

### Obtaining an API key

```bash
curl -X POST http://localhost:8080/api/v1/subscriptions \
  -H "Content-Type: application/json" \
  -d '{
    "name": "My Subscription",
    "filters": {"change_types": ["new"]},
    "channels": [{"type": "webhook", "config": {"url": "https://example.com/hook"}}]
  }'
```

The 201 response is the subscription plus an `api_key` field. Store it securely: it cannot be retrieved again.

## Rate Limiting

The server applies one global limit of 100 requests per minute per client IP. Requests over the limit receive `429 Too Many Requests`. There are no tiers and no per-key quotas on the API.

---

## Endpoints

### Health

| Method | Path | Description |
|--------|------|-------------|
| GET | `/health` | Database and registry status (the registry is probed at its `/v0/health`). Returns 200 with `"status": "healthy"`, or 503 when degraded |
| GET | `/ready` | Readiness. Returns 200 `{"status":"ready"}` when the database answers, else 503 |

### Subscriptions

#### Create Subscription

```http
POST /api/v1/subscriptions
Content-Type: application/json
```

**Request body:**

```json
{
  "name": "My DeFi Alerts",
  "description": "Notifications for DeFi-related MCP servers",
  "filters": {
    "namespaces": ["io.github.*", "com.defi.*"],
    "keywords": ["swap", "ethereum", "blockchain"],
    "change_types": ["new", "updated"]
  },
  "channels": [
    {
      "type": "discord",
      "config": {
        "webhook_url": "https://discord.com/api/webhooks/ID/TOKEN"
      }
    }
  ]
}
```

| Field | Rules |
|-------|-------|
| `name` | Required, 1 to 255 characters |
| `description` | Optional, up to 1000 characters |
| `filters` | Required object. Keys: `namespaces` (glob patterns), `keywords`, `servers` (exact names), `change_types` (`new`, `updated`, `removed`), `package_types` (for example `npm`, `pypi`). An empty object matches every change |
| `channels` | Required, 1 to 10 entries. `type` is one of `discord`, `slack`, `email`, `webhook`, `telegram`, `teams` |

Channel `config` keys by type:

| Type | Keys |
|------|------|
| `discord` | `webhook_url`, optional `username`, `avatar_url` |
| `slack` | `slack_webhook_url`, optional `slack_channel` |
| `email` | `email`, optional `digest` |
| `webhook` | `url`, optional `method`, `headers`, `secret` |
| `telegram` | `telegram_chat_id`, `telegram_bot_token` |
| `teams` | `teams_webhook_url` |

**Response (201 Created):**

```json
{
  "id": "550e8400-e29b-41d4-a716-446655440000",
  "name": "My DeFi Alerts",
  "description": "Notifications for DeFi-related MCP servers",
  "filters": {
    "namespaces": ["io.github.*", "com.defi.*"],
    "keywords": ["swap", "ethereum", "blockchain"],
    "change_types": ["new", "updated"]
  },
  "channels": [...],
  "status": "active",
  "api_key": "mcpw_<64 hex characters>",
  "api_key_hint": "<last 4 characters of the key>",
  "notification_count": 0,
  "created_at": "2026-01-15T12:00:00Z",
  "updated_at": "2026-01-15T12:00:00Z",
  "last_reset": "2026-01-15T12:00:00Z"
}
```

#### List Subscriptions

```http
GET /api/v1/subscriptions
```

Requires an API key. The response contains only the subscription the key belongs to; no request can list other subscriptions. A request without a key gets `401`.

| Parameter | Type | Description |
|-----------|------|-------------|
| `limit` | integer | Max results (default 20, max 100) |
| `offset` | integer | Pagination offset |

**Response (200 OK):**

```json
{
  "subscriptions": [...],
  "total": 1,
  "limit": 20,
  "offset": 0
}
```

#### Get, Update, Delete

These require the subscription's API key (see [Authentication](#authentication)).

```http
GET    /api/v1/subscriptions/{id}
PUT    /api/v1/subscriptions/{id}
DELETE /api/v1/subscriptions/{id}
```

`PUT` accepts any of `name`, `description`, `filters` and `channels` and returns the updated subscription:

```json
{
  "name": "Updated Name",
  "filters": {
    "keywords": ["new-keyword"]
  }
}
```

`DELETE` returns `204 No Content`.

#### Pause and Resume

```http
POST /api/v1/subscriptions/{id}/pause     -> {"status": "paused"}
POST /api/v1/subscriptions/{id}/resume    -> {"status": "active"}
```

#### Test Subscription

```http
POST /api/v1/subscriptions/{id}/test
```

Sends a real test message through every channel with the same sender code as live delivery and returns `{"success": bool, "message": "...", "results": [{"channel_id", "type", "success", "error"}]}`. The status is `200` even when a channel fails, and `503` when the daemon has no dispatcher. See [Test Subscription](api/subscriptions.md#test-subscription). To check a single webhook URL, use [`POST /api/v1/webhooks/test`](#test-a-webhook-url).

#### Subscription Notifications

```http
GET /api/v1/subscriptions/{id}/notifications?limit=50
```

Returns an array of delivery records (`status`, `attempts`, `sent_at`, `error`). `limit` defaults to 50, max 100.

---

### Changes

#### List Changes

```http
GET /api/v1/changes
```

| Parameter | Type | Description |
|-----------|------|-------------|
| `since` | RFC 3339 timestamp | Only changes detected after this time. Default: the last 24 hours. A malformed value returns 400 |
| `server` | string | Exact server name |
| `type` | string | `new`, `updated` or `removed` |
| `namespace` | string | Namespace (`io.github.acme`) or glob (`io.github.*`) |
| `keywords` | string | Comma-separated, matched against name and description, any one is enough |
| `limit` | integer | Max results (default 100, max 500), applied after the filters |

**Response (200 OK):**

```json
{
  "changes": [
    {
      "id": "6f1d3f0e-8c1a-4b53-9a43-0a6d2f3a9b11",
      "snapshot_id": "...",
      "server_name": "io.github.user/my-mcp-server",
      "change_type": "updated",
      "previous_version": "1.0.0",
      "new_version": "1.1.0",
      "field_changes": [
        {
          "field": "version",
          "old_value": "1.0.0",
          "new_value": "1.1.0"
        }
      ],
      "server": {...},
      "detected_at": "2026-01-15T12:00:00Z"
    }
  ],
  "total_count": 1
}
```

`total_count` is the number of changes in this response, not a registry-wide total. There is no cursor pagination: narrow the window with `since` and `limit`.

#### Get Change

```http
GET /api/v1/changes/{id}
```

`id` is the change UUID. Returns one change object, 400 for a malformed id, 404 when it does not exist.

---

### Servers

Server data is read live from the official MCP Registry (`registry.url` in your config).

#### List Servers

```http
GET /api/v1/servers
```

Returns every server the registry lists. `?search=<text>` keeps the servers whose name contains the text (matched by the registry, names only, at most 100 unless `limit` is given) and `?limit=<n>` caps the result at n (maximum 500):

```json
{
  "servers": [
    {
      "name": "io.github.user/my-mcp-server",
      "description": "A useful MCP server",
      "repository": {
        "url": "https://github.com/user/my-mcp-server",
        "source": "github"
      },
      "version_detail": {
        "version": "1.0.0",
        "is_latest": true
      },
      "packages": [
        {
          "registry_type": "npm",
          "name": "@user/my-mcp-server",
          "version": "1.0.0"
        }
      ],
      "remotes": [
        {
          "transport_type": "streamable-http",
          "url": "https://example.com/mcp"
        }
      ],
      "created_at": "2026-01-01T00:00:00Z",
      "updated_at": "2026-01-15T12:00:00Z"
    }
  ],
  "count": 1
}
```

#### Get Server

```http
GET /api/v1/servers/{name}
```

Returns the latest version of one server (404 when unknown). Server names contain a slash, so percent-encode it: `io.github.user%2Fmy-mcp-server`.

#### Server Change History

```http
GET /api/v1/servers/{name}/changes?limit=50
```

Returns an array of changes for that server, newest first. `limit` defaults to 50, max 100.

---

### Feeds

```http
GET /api/v1/feeds/rss
GET /api/v1/feeds/atom
GET /api/v1/feeds/json
```

Each feed lists up to 100 changes from the last 7 days. Items are titled `New: <name>`, `Updated: <name>` or `Removed: <name>` and link to the server's page on the official registry. The feeds take no query parameters. Content types are `application/rss+xml`, `application/atom+xml` and `application/feed+json`.

---

### Statistics

```http
GET /api/v1/stats
```

```json
{
  "total_subscriptions": 12,
  "active_subscriptions": 10,
  "total_changes": 1500,
  "changes_last_24h": 45,
  "total_notifications": 25000,
  "last_poll_time": "2026-01-15T12:00:00Z",
  "server_count": 523,
  "poll_interval_seconds": 300
}
```

---

### Test a Webhook URL

```http
POST /api/v1/webhooks/test
Content-Type: application/json
```

```json
{
  "url": "https://example.com/hook",
  "headers": {"Authorization": "Bearer token"}
}
```

Requires an API key. Sends one `{"type": "test", ...}` JSON POST to `url` (10 second timeout). The daemon refuses a `url` that is not http or https, or that is or resolves to a loopback, private, link-local or cloud metadata address (`400`). It follows at most three redirects and checks each one. It answers 200 with `{"status": "success", "status_code": 200}`, or `{"status": "error", "error": "..."}` when the request could not be made. `url` is required and must be a valid URL. The body also accepts `secret`, which this endpoint does not use for signing.

---

## Webhook Payload Format

A `webhook` channel receives a JSON POST (or PUT, per `method`) for every matching change:

```json
{
  "event_type": "server.updated",
  "event_id": "6f1d3f0e-8c1a-4b53-9a43-0a6d2f3a9b11",
  "timestamp": "2026-01-15T12:00:00Z",
  "server": {
    "name": "io.github.user/my-mcp-server",
    "description": "...",
    "version": "1.1.0",
    "previous_version": "1.0.0",
    "repository": {"url": "https://github.com/user/my-mcp-server", "source": "github"},
    "packages": [{"registry_type": "npm", "name": "@user/my-mcp-server"}],
    "remotes": []
  },
  "changes": [
    {"field": "version", "old_value": "1.0.0", "new_value": "1.1.0"}
  ],
  "registry_url": "https://registry.modelcontextprotocol.io/..."
}
```

`event_type` is `server.new`, `server.updated` or `server.removed`. Requests carry `Content-Type: application/json`, `User-Agent: MCP-Notify/1.0`, any custom `headers` from the channel config, and `X-Timestamp` (Unix seconds).

### Webhook Signature Verification

When the channel has a `secret`, each request carries `X-Signature-256: sha256=<hex>` (also sent as `X-Hub-Signature-256`). The value is the hex HMAC-SHA256 of the raw request body, keyed with the secret:

```python
import hmac
import hashlib

def verify_signature(raw_body: bytes, signature: str, secret: str) -> bool:
    expected = "sha256=" + hmac.new(secret.encode(), raw_body, hashlib.sha256).hexdigest()
    return hmac.compare_digest(expected, signature)

# Usage
is_valid = verify_signature(
    request.body,
    request.headers.get("X-Signature-256"),
    your_secret
)
```

### Retry Behavior

A failed delivery is retried by the webhook sender up to `notifications.webhook.retry_attempts` times (default 3), waiting `retry_delay` (default 2s) multiplied by the attempt number. Deliveries that still fail are stored as `pending` in the `notifications` table and sent again with exponential backoff (5s doubling, capped at one hour). After the first send and `notifications.delivery.max_retries` retries (default 5) the notification is marked `dead_letter`. Because the queue is the database, it survives a restart.

---

## Error Format

Errors from the handlers use this shape:

```json
{
  "error": "Validation failed",
  "details": {
    "info": "Key: 'CreateSubscriptionRequest.Channels' Error:Field validation for 'Channels' failed on the 'required' tag"
  }
}
```

| HTTP Status | Meaning |
|-------------|---------|
| 400 | Malformed JSON, failed validation, bad `since` or UUID |
| 401 | Missing or invalid subscription API key (`{"error": "API key required"}` or `{"error": "invalid API key"}`) |
| 404 | Subscription, change or server not found |
| 429 | Per-IP rate limit exceeded |
| 500 | Server error |
| 503 | `/health` degraded or `/ready` database unreachable |

---

## Go Client

The repository ships a Go client in `pkg/client`:

```go
import "github.com/nirholas/mcp-notify/pkg/client"

c := client.New("http://localhost:8080", client.WithAPIKey("mcpw_..."))
changes, err := c.ListChanges(ctx, nil)
```

There are no published JavaScript or Python client packages. Any HTTP client works against the endpoints above.

---

## OpenAPI Specification

The daemon serves its spec at `/api/openapi.yaml` and a Swagger UI at `/api/docs` (both outside `/api/v1`). Both are on the same host and port as the API, for example `http://localhost:8080/api/docs`. The same file is in the repository at [api/openapi.yaml](https://github.com/nirholas/mcp-notify/blob/main/api/openapi.yaml). Import it into Postman or Insomnia, or use it to generate a client. A test (`internal/api/openapi_test.go`) fails the build when the spec and the router disagree on a route, method or auth requirement.
