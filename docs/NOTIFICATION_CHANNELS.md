# Notification Channels

MCP Notify supports multiple notification channels to deliver alerts about MCP Registry changes. This guide covers configuration and best practices for each channel.

## Table of Contents

- [Discord](#discord)
- [Slack](#slack)
- [Email](#email)
- [Webhook](#webhook)
- [Telegram](#telegram)
- [Microsoft Teams](#microsoft-teams)
- [RSS Feed](#rss-feed)
- [Best Practices](#best-practices)

---

## Discord

Send rich embed notifications to Discord channels via webhooks.

### Setup

1. **Create Webhook in Discord:**
   - Open Server Settings → Integrations → Webhooks
   - Click "New Webhook"
   - Select the channel for notifications
   - Copy the webhook URL

2. **Configure in MCP Notify:**

```json
{
  "type": "discord",
  "config": {
    "webhook_url": "https://discord.com/api/webhooks/123456789/abcdefg..."
  }
}
```

### Message Format

Discord notifications include:
- **Title**: Server name and change type
- **Color**: Green (new), blue (updated), red (removed)
- **Fields**: Version changes, description, repository link
- **Timestamp**: When the change was detected

### Advanced Options

```json
{
  "type": "discord",
  "config": {
    "webhook_url": "https://discord.com/api/webhooks/...",
    "username": "MCP Notify Bot",
    "avatar_url": "https://example.com/avatar.png",
    "thread_id": "123456789"
  }
}
```

| Option | Description |
|--------|-------------|
| `username` | Custom bot username (optional) |
| `avatar_url` | Custom bot avatar (optional) |
| `thread_id` | Post to specific thread (optional) |

---

## Slack

Send Block Kit formatted messages to Slack channels.

### Setup

1. **Create Incoming Webhook:**
   - Go to [Slack API Apps](https://api.slack.com/apps)
   - Create a new app or select existing
   - Go to "Incoming Webhooks" → Enable
   - Add New Webhook to Workspace
   - Select the channel
   - Copy the webhook URL

2. **Configure in MCP Notify:**

```json
{
  "type": "slack",
  "config": {
    "slack_webhook_url": "https://hooks.slack.com/services/T000/B000/XXXX"
  }
}
```

### Message Format

Slack notifications use Block Kit for rich formatting:

```
┌─────────────────────────────────────┐
│ 🆕 New MCP Server                   │
│                                     │
│ io.github.user/my-mcp-server        │
│                                     │
│ Description: A useful server for... │
│ Version: 1.0.0                      │
│                                     │
│ [View in Registry] [Repository]     │
└─────────────────────────────────────┘
```

### Advanced Options

```json
{
  "type": "slack",
  "config": {
    "slack_webhook_url": "https://hooks.slack.com/services/T000/B000/XXXX",
    "slack_channel": "#mcp-updates"
  }
}
```

---

## Email

Receive notifications via email with HTML formatting.

### Setup

1. **Configure in MCP Notify:**

```json
{
  "type": "email",
  "config": {
    "email": "user@example.com"
  }
}
```

Each email channel takes one address in `email`. For several recipients, add one channel per address (a subscription can hold up to 10 channels).

### Message Format

Emails include:
- **Subject**: names the change type and the server, for example "New MCP Server: io.github.user/my-server"
- **HTML Body**: Formatted with server details and links
- **Plain Text**: Fallback for text-only clients

### Digest Mode

Instead of immediate notifications, receive a digest:

```json
{
  "type": "email",
  "config": {
    "email": "user@example.com",
    "digest": "daily"
  }
}
```

| Digest Option | Description |
|---------------|-------------|
| `immediate` | Send immediately (default) |
| `hourly` | One email at minute 0 with the last hour's changes |
| `daily` | One email at 09:00 UTC with the last 24 hours |
| `weekly` | One email on Sunday at 09:00 UTC with the last 7 days |

Digest times are fixed by the digest scheduler (`internal/scheduler/digest.go`) and are not configurable per channel. Only the changes that match the subscription's filters are included, and a run with no matching change sends nothing. Other values are rejected with 400.

---

## Webhook

Send notifications to any HTTP endpoint.

### Setup

```json
{
  "type": "webhook",
  "config": {
    "url": "https://your-server.example.com/webhook",
    "method": "POST",
    "secret": "your-signing-secret"
  }
}
```

### Payload Format

```json
{
  "event_type": "server.updated",
  "event_id": "6f1d3f0e-8c1a-4b53-9a43-0a6d2f3a9b11",
  "timestamp": "2026-01-15T12:00:00Z",
  "server": {
    "name": "io.github.user/my-mcp-server",
    "description": "A useful MCP server",
    "version": "1.1.0",
    "previous_version": "1.0.0",
    "repository": {"url": "https://github.com/user/my-mcp-server", "source": "github"}
  },
  "changes": [
    {"field": "version", "old_value": "1.0.0", "new_value": "1.1.0"}
  ],
  "registry_url": "https://registry.modelcontextprotocol.io/..."
}
```

`event_type` is `server.new`, `server.updated` or `server.removed`. See [Webhooks](api/webhooks.md) for the full field list.

### Request Headers

```
Content-Type: application/json
User-Agent: MCP-Notify/1.0
X-Timestamp: 1704067200
X-Signature-256: sha256=abc123...
X-Hub-Signature-256: sha256=abc123...
```

The two signature headers are sent only when a `secret` is configured. They carry the same value. Custom `headers` from the channel config are added to every request.

### Signature Verification

The signature is the hex HMAC-SHA256 of the raw request body, prefixed with `sha256=`:

**Python:**
```python
import hmac
import hashlib

def verify(raw_body: bytes, signature: str, secret: str) -> bool:
    expected = "sha256=" + hmac.new(secret.encode(), raw_body, hashlib.sha256).hexdigest()
    return hmac.compare_digest(expected, signature)
```

**Node.js:**
```javascript
const crypto = require('crypto');

function verify(rawBody, signature, secret) {
  const expected = 'sha256=' + crypto
    .createHmac('sha256', secret)
    .update(rawBody)
    .digest('hex');
  const a = Buffer.from(expected);
  const b = Buffer.from(signature);
  return a.length === b.length && crypto.timingSafeEqual(a, b);
}
```

**Go:**
```go
func Verify(rawBody []byte, signature, secret string) bool {
    mac := hmac.New(sha256.New, []byte(secret))
    mac.Write(rawBody)
    expected := "sha256=" + hex.EncodeToString(mac.Sum(nil))
    return hmac.Equal([]byte(expected), []byte(signature))
}
```

### Advanced Options

```json
{
  "type": "webhook",
  "config": {
    "url": "https://your-server.com/webhook",
    "method": "POST",
    "secret": "your-secret",
    "headers": {
      "Authorization": "Bearer token123"
    }
  }
}
```

Timeout and retries are server settings (`notifications.webhook.timeout` and `notifications.webhook.retry_attempts` in your config), not per channel.

---

## Telegram

Send notifications to Telegram chats or channels.

### Setup

1. **Create a Bot:**
   - Message [@BotFather](https://t.me/BotFather) on Telegram
   - Send `/newbot` and follow instructions
   - Copy the bot token

2. **Get Chat ID:**
   - Add your bot to a group/channel
   - Send a message to the group
   - Visit `https://api.telegram.org/bot<TOKEN>/getUpdates`
   - Find your chat_id in the response

3. **Configure in MCP Notify:**

```json
{
  "type": "telegram",
  "config": {
    "telegram_bot_token": "123456789:ABCdefGHIjklMNOpqrsTUVwxyz",
    "telegram_chat_id": "-1001234567890"
  }
}
```

### Message Format

```
🆕 New MCP Server

📦 io.github.user/my-mcp-server

📝 A useful server for data processing

📌 Version: 1.0.0

🔗 Repository | 📦 npm
```

### Full Example

```json
{
  "type": "telegram",
  "config": {
    "telegram_bot_token": "123456789:ABCdefGHIjklMNOpqrsTUVwxyz",
    "telegram_chat_id": "-1001234567890"
  }
}
```

Telegram messages are sent with MarkdownV2 formatting. There are no per-channel options beyond the bot token and chat ID.

---

## Microsoft Teams

Send Adaptive Cards to Microsoft Teams channels.

### Setup

1. **Create Incoming Webhook:**
   - In Teams, go to the channel
   - Click "..." → Connectors
   - Find "Incoming Webhook" → Configure
   - Name it and copy the URL

2. **Configure in MCP Notify:**

```json
{
  "type": "teams",
  "config": {
    "teams_webhook_url": "https://example.webhook.office.com/webhookb2/..."
  }
}
```

### Card Format

Teams notifications use Adaptive Cards:

```
┌─────────────────────────────────────┐
│ [MCP Notify Icon]                    │
│                                     │
│ New MCP Server                      │
│ io.github.user/my-mcp-server        │
│                                     │
│ Version: 1.0.0                      │
│ Description: A useful server...     │
│                                     │
│ [View] [Repository] [NPM Package]   │
└─────────────────────────────────────┘
```

---

## RSS Feed

Read changes as an RSS, Atom or JSON feed. No account or API key is needed.

### Endpoints

| Feed | URL |
|------|-----|
| RSS | `/api/v1/feeds/rss` |
| Atom | `/api/v1/feeds/atom` |
| JSON Feed | `/api/v1/feeds/json` |

Each feed lists up to 100 changes from the last 7 days. The feeds take no query parameters: to receive only some changes, create a subscription with filters and a chat or webhook channel.

### Example Feed URL

```
http://localhost:8080/api/v1/feeds/rss
```

`http://localhost:8080` is the address the daemon listens on by default. Replace it with the URL of your own deployment.

### Using in Feed Readers

Add the feed URL to your preferred reader:
- **Feedly**: Click "+" → Paste URL
- **Inoreader**: Feeds → Add → Paste URL
- **Thunderbird**: File → Subscribe → Paste URL

---

## Best Practices

### 1. Use Specific Filters

Don't subscribe to all changes. Use filters to receive relevant updates:

```json
{
  "filters": {
    "namespaces": ["io.github.your-org/*"],
    "keywords": ["your-keyword"],
    "change_types": ["new", "updated"]
  }
}
```

### 2. Configure Multiple Channels

Set up redundant channels for critical subscriptions:

```json
{
  "channels": [
    {"type": "slack", "config": {...}},
    {"type": "email", "config": {...}}
  ]
}
```

### 3. Use Digests for Non-Urgent Updates

Reduce notification fatigue with digests:

```json
{
  "type": "email",
  "config": {
    "digest": "daily"
  }
}
```

### 4. Secure Your Webhooks

Always configure and verify webhook signatures:

```json
{
  "type": "webhook",
  "config": {
    "url": "https://...",
    "secret": "strong-random-secret"
  }
}
```

### 5. Test Before Going Live

Send a test request to a webhook URL before you attach it to a subscription. The endpoint needs the API key of any existing subscription (replace `http://localhost:8080` with your deployment URL):

```bash
curl -X POST http://localhost:8080/api/v1/webhooks/test \
  -H "X-API-Key: $API_KEY" \
  -H "Content-Type: application/json" \
  -d '{"url": "https://your-server.example.com/webhook"}'
```

### 6. Monitor Delivery Status

Fetch the subscription (with its API key) to see per-channel `success_count`, `failure_count`, `last_error`, or list delivery records with `GET /api/v1/subscriptions/{id}/notifications`:

- Success and failure counts per channel
- Failed deliveries and their errors
- Retry status (`attempts`, `status`)

### 7. Handle Rate Limits

Each channel has specific rate limits:

| Channel | Rate Limit |
|---------|------------|
| Discord | 30/minute per webhook |
| Slack | 1/second per webhook |
| Telegram | 30/second per bot |
| Email | Varies by provider |

MCP Notify automatically handles rate limiting with queuing.

---

## Troubleshooting

### Discord

**Issue**: Webhook returns 401 Unauthorized
- **Fix**: Check if webhook URL is still valid in Discord settings

**Issue**: Messages not appearing
- **Fix**: Ensure bot has permission to post in channel

### Slack

**Issue**: "channel_not_found" error
- **Fix**: Re-add webhook to correct channel

**Issue**: Messages truncated
- **Fix**: Reduce message content or use attachment format

### Email

**Issue**: Emails going to spam
- **Fix**: Add sender to allowlist, check SPF/DKIM records

**Issue**: Not receiving emails
- **Fix**: Check spam folder, verify email address

### Webhook

**Issue**: Signature mismatch
- **Fix**: Ensure you're using raw body for verification

**Issue**: Timeout errors
- **Fix**: Increase timeout or optimize endpoint

### Telegram

**Issue**: "Chat not found" error
- **Fix**: Ensure bot is added to chat and has message permission

**Issue**: "Forbidden: bot is not a member"
- **Fix**: Add bot to channel as admin
