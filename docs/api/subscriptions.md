# Subscriptions API

Manage notification subscriptions for MCP Registry changes.

All examples use `http://localhost:8080`, the default listen address. Replace it with the URL of your own deployment. See [Authentication](authentication.md) for which routes need the subscription's API key.

## List Subscriptions

```http
GET /api/v1/subscriptions
```

Requires an API key, sent as `X-API-Key`, `Authorization: Bearer` or `?api_key=`. A key belongs to exactly one subscription, so the list holds that subscription and nothing else: `total` is always 1, and `subscriptions` is empty when `offset` is above 0. A request without a key, or with an unknown key, gets `401`. The endpoint cannot be used to enumerate other callers' subscriptions. Channel webhook URLs and secrets are masked in the output.

A paused subscription can still list itself, so it can find its ID and resume.

### Query Parameters

| Parameter | Type | Default | Description |
|-----------|------|---------|-------------|
| `limit` | integer | 20 | Maximum results (1-100) |
| `offset` | integer | 0 | Pagination offset |

### Response

```json
{
  "subscriptions": [
    {
      "id": "550e8400-e29b-41d4-a716-446655440000",
      "name": "My DeFi Alerts",
      "description": "Track DeFi-related MCP servers",
      "status": "active",
      "filters": {
        "namespaces": ["io.github.defi*"],
        "keywords": ["swap", "trading"],
        "change_types": ["new", "updated"]
      },
      "channels": [
        {
          "id": "9b2f6c1e-0d4a-4f7b-8a5e-3c1d2e4f5a6b",
          "type": "discord",
          "config": {
            "webhook_url": "https://discord...xyz12"
          },
          "enabled": true,
          "success_count": 42,
          "failure_count": 0
        }
      ],
      "api_key_hint": "a1b2",
      "notification_count": 42,
      "last_notified": "2026-01-05T10:30:00Z",
      "created_at": "2026-01-01T00:00:00Z",
      "updated_at": "2026-01-05T10:30:00Z"
    }
  ],
  "total": 1,
  "limit": 20,
  "offset": 0
}
```

---

## Create Subscription

```http
POST /api/v1/subscriptions
```

### Request Body

```json
{
  "name": "My DeFi Alerts",
  "description": "Track DeFi-related MCP servers",
  "filters": {
    "namespaces": ["io.github.defi*"],
    "keywords": ["swap", "trading", "liquidity"],
    "change_types": ["new", "updated", "removed"]
  },
  "channels": [
    {
      "type": "discord",
      "config": {
        "webhook_url": "https://discord.com/api/webhooks/ID/TOKEN",
        "username": "MCP Notify"
      }
    },
    {
      "type": "email",
      "config": {
        "email": "alerts@example.com",
        "digest": "daily"
      }
    }
  ]
}
```

### Fields

| Field | Type | Required | Description |
|-------|------|----------|-------------|
| `name` | string | Yes | Subscription name (1-255 chars) |
| `description` | string | No | Optional description (max 1000 chars) |
| `filters` | object | Yes | Filter criteria. An empty object matches every change |
| `filters.namespaces` | string[] | No | Server name patterns, see [Filter Matching](#filter-matching) |
| `filters.keywords` | string[] | No | Case-insensitive keywords searched in the server name and description |
| `filters.servers` | string[] | No | Exact server names |
| `filters.change_types` | string[] | No | `new`, `updated`, `removed` |
| `filters.package_types` | string[] | No | Package registry types such as `npm` or `pypi` |
| `channels` | array | Yes | 1 to 10 notification channels |

### Channel Types

| Type | Config keys |
|------|-------------|
| `discord` | `webhook_url`, optional `username`, `avatar_url` |
| `slack` | `slack_webhook_url`, optional `slack_channel` |
| `email` | `email`, optional `digest` |
| `webhook` | `url`, optional `method`, `headers`, `secret` |
| `telegram` | `telegram_chat_id`, `telegram_bot_token` |
| `teams` | `teams_webhook_url` |

### Channel types the server has not enabled

Some channel types are switched off until the operator turns them on. If the request names one, nothing is created and the response is `400` with the type and the setting in `details.info`:

```json
{
  "error": "Channel type not enabled",
  "details": {
    "info": "email notifications are disabled on this server: set notifications.email.enabled (environment variable MCP_WATCH_NOTIFICATIONS_EMAIL_ENABLED) to true and configure notifications.email.smtp"
  }
}
```

| Type | Setting that turns it on | On by default |
|------|--------------------------|---------------|
| `email` | `notifications.email.enabled`, plus `notifications.email.smtp` | No |
| `discord` | `notifications.discord.enabled` | Yes |
| `slack` | `notifications.slack.enabled` | Yes |
| `webhook` | `notifications.webhook.enabled` | Yes |
| `telegram`, `teams` | none, always available | Yes |

The same check runs on update when the request sends `channels`. See the [configuration reference](../deployment/configuration.md).

### Response

Status `201 Created` with the full subscription and the API key:

```json
{
  "id": "550e8400-e29b-41d4-a716-446655440000",
  "name": "My DeFi Alerts",
  "status": "active",
  "api_key": "mcpw_<64 hex characters>",
  "api_key_hint": "a1b2",
  "created_at": "2026-01-05T12:00:00Z"
}
```

The response also includes `description`, `filters` and `channels`. The `api_key` is only returned on creation. Store it securely.

---

## Get Subscription

```http
GET /api/v1/subscriptions/{id}
```

Requires the subscription's API key.

### Path Parameters

| Parameter | Type | Description |
|-----------|------|-------------|
| `id` | string | Subscription UUID |

### Response

Returns one subscription object (see the list response).

---

## Update Subscription

```http
PUT /api/v1/subscriptions/{id}
```

Requires the subscription's API key.

### Request Body

All fields are optional. Only provided fields are updated. When `channels` is present, it replaces the existing channels.

```json
{
  "name": "Updated Name",
  "filters": {
    "keywords": ["new", "keywords"]
  },
  "channels": [
    {
      "type": "slack",
      "config": {
        "slack_webhook_url": "https://hooks.slack.com/services/T000/B000/XXXX"
      }
    }
  ]
}
```

### Response

Returns the updated subscription object.

---

## Delete Subscription

```http
DELETE /api/v1/subscriptions/{id}
```

Requires the subscription's API key. Returns `204 No Content` with an empty body.

---

## Pause Subscription

Temporarily stop notifications without deleting.

```http
POST /api/v1/subscriptions/{id}/pause
```

Requires the subscription's API key.

### Response

```json
{"status": "paused"}
```

---

## Resume Subscription

```http
POST /api/v1/subscriptions/{id}/resume
```

Requires the subscription's API key.

### Response

```json
{"status": "active"}
```

---

## Test Subscription

```http
POST /api/v1/subscriptions/{id}/test
```

Requires the subscription's API key.

Sends a real test message through every channel of the subscription. It uses the same sender code as live delivery, so a bad webhook URL, a revoked token or missing SMTP settings shows up here as that channel's error. Each channel gets at most 15 seconds. The test is not stored as a notification and does not change the channel's delivery counters.

### Response

The status is `200` even when a channel fails. Check `success` and each entry of `results`.

```json
{
  "message": "One or more channels failed the test notification",
  "success": false,
  "results": [
    {
      "channel_id": "9b2f6c1e-0d4a-4f7b-8a5e-3c1d2e4f5a6b",
      "type": "discord",
      "success": true
    },
    {
      "channel_id": "4a7d8e90-1b2c-4d3e-8f50-6a7b8c9d0e1f",
      "type": "slack",
      "success": false,
      "error": "slack webhook returned status 404"
    }
  ]
}
```

A channel whose type the server has switched off (for example a subscription created while email was on, before the operator turned it off) has `"disabled": true` and an error naming the setting that enables it, such as `email notifications are disabled on this server: set notifications.email.enabled ...`. The delivery log for that subscription (`GET /subscriptions/{id}/notifications`) records the same text as a `failed` notification, and the daemon does not retry it.

`503` means the daemon process has no notification dispatcher (the API is running without one). A subscription with no channels returns `success: true` with an empty `results` array.

To check a webhook URL before you attach it to a subscription, use [`POST /api/v1/webhooks/test`](webhooks.md#testing-webhooks) with any subscription's API key.

---

## Subscription Notifications

```http
GET /api/v1/subscriptions/{id}/notifications?limit=50
```

Requires the subscription's API key. Returns a JSON array of delivery records with `status` (`pending` waits for a retry or for a paused channel, `sent`, `failed` will not be retried, `dead_letter` used every retry), `attempts`, `next_retry`, `sent_at` and `error`. `limit` defaults to 50, max 100.

---

## Filter Matching

A change must satisfy every filter category you set (AND between categories). Within one category, any entry may match (OR):

```json
{
  "filters": {
    "namespaces": ["io.github.defi*", "io.github.nft*"],
    "keywords": ["swap"],
    "change_types": ["new"]
  }
}
```

This matches changes that are:
- new servers (`change_types: new`)
- AND whose name matches `io.github.defi*` OR `io.github.nft*`
- AND whose name or description contains `swap`

### Empty Filters

Omitting a category matches all of it:

```json
{
  "filters": {
    "change_types": ["new"]
  }
}
```

Matches every new server, with no namespace or keyword filtering.

### Wildcard Matching

A namespace pattern is matched against the full server name. `*` alone matches everything, a trailing `*` matches a prefix, a leading `*` matches a suffix, and anything else must match exactly:

```json
{
  "filters": {
    "namespaces": ["io.github.anthropics/*", "com.example/*"]
  }
}
```

Matches every server whose name starts with `io.github.anthropics/` or `com.example/`.
