# Webhooks

Receive HTTP callbacks when MCP Registry changes match your subscription filters.

## Overview

A `webhook` channel sends a JSON request to your own HTTP endpoint for every change that matches the subscription. The sender is implemented in `internal/notifier/webhook`.

## Configuration

Add a webhook channel to your subscription:

```json
{
  "name": "My Webhook Alerts",
  "filters": {"change_types": ["new", "updated"]},
  "channels": [
    {
      "type": "webhook",
      "config": {
        "url": "https://your-server.example.com/webhooks/mcp",
        "secret": "your-hmac-secret",
        "method": "POST",
        "headers": {
          "Authorization": "Bearer your-token"
        }
      }
    }
  ]
}
```

### Configuration Options

| Field | Type | Required | Description |
|-------|------|----------|-------------|
| `url` | string | Yes | Your webhook endpoint URL (HTTPS recommended) |
| `secret` | string | No | HMAC-SHA256 secret used to sign each request |
| `method` | string | No | HTTP method, `POST` (default) or `PUT` |
| `headers` | object | No | Custom headers added to every request |

---

## Webhook Payload

When a change is detected, your endpoint receives:

```http
POST /webhooks/mcp HTTP/1.1
Host: your-server.example.com
Content-Type: application/json
User-Agent: MCP-Notify/1.0
X-Timestamp: 1704456600
X-Signature-256: sha256=a1b2c3d4e5f6...
X-Hub-Signature-256: sha256=a1b2c3d4e5f6...
```

The two signature headers carry the same value and are present only when a `secret` is configured. Custom `headers` from the channel config are added as well.

### Request Body

```json
{
  "event_type": "server.updated",
  "event_id": "6f1d3f0e-8c1a-4b53-9a43-0a6d2f3a9b11",
  "timestamp": "2026-01-05T10:30:00Z",
  "server": {
    "name": "io.github.user/my-mcp-server",
    "description": "My MCP integration",
    "version": "1.3.0",
    "previous_version": "1.2.0",
    "repository": {
      "url": "https://github.com/user/my-mcp-server",
      "source": "github"
    },
    "packages": [
      {"registry_type": "npm", "name": "@user/my-mcp-server", "version": "1.3.0"}
    ]
  },
  "changes": [
    {
      "field": "version",
      "old_value": "1.2.0",
      "new_value": "1.3.0"
    }
  ],
  "registry_url": "https://registry.modelcontextprotocol.io/..."
}
```

`event_id` is the change UUID, so it works for de-duplication. `timestamp` is the time the change was detected. `changes` appears only for updates.

---

## Signature Verification

With a `secret` configured, the signature is the hex HMAC-SHA256 of the raw request body, keyed with the secret, prefixed with `sha256=`. Compute it over the exact bytes you received, before any JSON parsing.

### Python

```python
import hmac
import hashlib

def verify_webhook(raw_body: bytes, signature: str, secret: str) -> bool:
    expected = "sha256=" + hmac.new(secret.encode(), raw_body, hashlib.sha256).hexdigest()
    return hmac.compare_digest(expected, signature)
```

### Node.js

```javascript
const crypto = require('crypto');

function verifyWebhook(rawBody, signature, secret) {
  const expected = 'sha256=' + crypto
    .createHmac('sha256', secret)
    .update(rawBody)
    .digest('hex');

  const a = Buffer.from(expected);
  const b = Buffer.from(signature);
  return a.length === b.length && crypto.timingSafeEqual(a, b);
}
```

### Go

```go
import (
    "crypto/hmac"
    "crypto/sha256"
    "encoding/hex"
)

func VerifyWebhook(rawBody []byte, signature, secret string) bool {
    h := hmac.New(sha256.New, []byte(secret))
    h.Write(rawBody)
    expected := "sha256=" + hex.EncodeToString(h.Sum(nil))

    return hmac.Equal([]byte(expected), []byte(signature))
}
```

---

## Response Requirements

Your endpoint must return a 2xx status. Any other status, or no answer within the sender timeout (`notifications.webhook.timeout`, default 10 seconds), counts as a failed delivery. Make your handler idempotent: the same change can be delivered more than once after a retry.

### Retry Behavior

The sender retries a failed request up to `notifications.webhook.retry_attempts` times (default 3), waiting `retry_delay` (default 2 seconds) multiplied by the attempt number. A delivery that still fails is stored as `pending` and sent again by the dispatcher with exponential backoff, and once the first send and `notifications.delivery.max_retries` retries are used the notification is marked `dead_letter` in the database.

---

## Event Types

| `event_type` | Description |
|--------------|-------------|
| `server.new` | A server was added to the registry |
| `server.updated` | A server's version or metadata changed |
| `server.removed` | A server was removed from the registry |

---

## Testing Webhooks

### Send a test request to a URL

`POST /api/v1/webhooks/test` sends one test request to a URL without changing any subscription. It needs an API key (any subscription's key works). All examples use `http://localhost:8080`, the default listen address; replace it with the URL of your own deployment.

```bash
curl -X POST "http://localhost:8080/api/v1/webhooks/test" \
  -H "X-API-Key: $API_KEY" \
  -H "Content-Type: application/json" \
  -d '{"url": "https://your-server.example.com/webhooks/mcp"}'
```

Your endpoint receives `{"type": "test", "message": "This is a test webhook from MCP Notify", "timestamp": "..."}`. The response is `{"status": "success", "status_code": 200}`, or `{"status": "error", "error": "..."}` when the request could not be sent. The test request is not signed.

### Which addresses are refused

The daemon will not send to its own network. A `url` that is not `http` or `https`, an internal host name such as `localhost` or `*.internal`, or an address in a loopback, private (`10/8`, `172.16/12`, `192.168/16`, `fc00::/7`), link-local (including the cloud metadata address `169.254.169.254`) or other reserved range gets `400`. The check runs on the address the daemon actually connects to after DNS resolution, so a host name that resolves to a private address is refused too, and each of up to three redirects is checked again. Webhook, Slack, Discord and Teams channels follow the same rule, and `POST` or `PUT` on `/subscriptions` rejects such URLs at once.

To notify a service on your own network on purpose, set `notifications.allow_private_targets: true` in the daemon's config. It is off by default.

### Using webhook.site

For a throwaway endpoint, use [webhook.site](https://webhook.site) to get a temporary URL and put it in the channel config:

```json
{
  "channels": [{
    "type": "webhook",
    "config": {
      "url": "https://webhook.site/your-unique-id"
    }
  }]
}
```

---

## Security Best Practices

1. **Use HTTPS** so the payload and your custom headers are encrypted in transit.
2. **Verify signatures** on every request when a secret is set.
3. **Check `X-Timestamp`** and reject requests older than a few minutes, to limit replays. The timestamp is not part of the signed bytes.
4. **Use a unique secret** per subscription.
5. **De-duplicate on `event_id`.**

```python
import time

MAX_AGE_SECONDS = 300  # 5 minutes

def is_timestamp_valid(timestamp: str) -> bool:
    return abs(int(time.time()) - int(timestamp)) < MAX_AGE_SECONDS
```

---

## Debugging

### Check delivery status

A subscription's channels report delivery counters. Fetch it with its API key:

```bash
curl "http://localhost:8080/api/v1/subscriptions/$SUBSCRIPTION_ID" \
  -H "X-API-Key: $API_KEY"
```

Each entry in `channels` includes:

```json
{
  "type": "webhook",
  "enabled": true,
  "success_count": 42,
  "failure_count": 2,
  "last_success": "2026-01-05T10:30:00Z",
  "last_failure": "2026-01-04T08:15:00Z",
  "last_error": "unexpected status code 500: ..."
}
```

Per-delivery records are available from `GET /api/v1/subscriptions/{id}/notifications`.
