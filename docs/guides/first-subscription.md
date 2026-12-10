# Your First Subscription

Learn how to create a subscription that matches your needs.

## Understanding Subscriptions

A subscription defines:
1. **Filters** - Which changes you care about
2. **Channels** - How you want to be notified

## Creating via API

The examples use `http://localhost:8080`, the address the daemon listens on by default. Replace it with the URL of your own deployment. Creating a subscription needs no credentials: the response contains the subscription's own API key, shown once.

### Basic Subscription (All Changes)

```bash
curl -X POST http://localhost:8080/api/v1/subscriptions \
  -H "Content-Type: application/json" \
  -d '{
    "name": "All MCP Changes",
    "filters": {},
    "channels": [{
      "type": "discord",
      "config": {
        "webhook_url": "https://discord.com/api/webhooks/ID/TOKEN"
      }
    }]
  }'
```

The response includes `id` and `api_key`. Save both: you need them to manage the subscription later.

### Filtered Subscription

```bash
curl -X POST http://localhost:8080/api/v1/subscriptions \
  -H "Content-Type: application/json" \
  -d '{
    "name": "AI Tool Updates",
    "description": "Track AI and ML related MCP servers",
    "filters": {
      "keywords": ["ai", "ml", "llm", "gpt", "claude"],
      "change_types": ["new", "updated"]
    },
    "channels": [{
      "type": "discord",
      "config": {
        "webhook_url": "https://discord.com/api/webhooks/ID/TOKEN"
      }
    }]
  }'
```

---

## Creating via CLI

`mcp-notify-cli` talks to `http://localhost:8080` unless you point it elsewhere with `mcp-notify-cli config set api_endpoint <url>`.

```bash
# Simple subscription
mcp-notify-cli subscribe \
  --name "My Alerts" \
  --discord-webhook "https://discord.com/api/webhooks/ID/TOKEN"

# With keyword filters (comma separated) and a namespace pattern
mcp-notify-cli subscribe \
  --name "AI Updates" \
  --filter "ai,ml,llm" \
  --namespace "io.github.*" \
  --discord-webhook "https://discord.com/api/webhooks/ID/TOKEN"
```

The command prints the subscription ID and its API key. Add `--save` to remember the name and ID in the CLI's local config. The CLI sets keyword and namespace filters only; use the API for `change_types`.

---

## Filter Examples

### Track Specific Publishers

Namespace patterns match the full server name; a trailing `*` matches a prefix.

```json
{
  "filters": {
    "namespaces": ["io.github.anthropics/*", "com.example/*"]
  }
}
```

### New Servers Only

```json
{
  "filters": {
    "change_types": ["new"]
  }
}
```

### Keyword Matching

```json
{
  "filters": {
    "keywords": ["database", "sql", "postgres"]
  }
}
```

### Combined Filters

Filters use AND logic between categories, OR within:

```json
{
  "filters": {
    "namespaces": ["io.github.anthropics/*", "com.example/*"],
    "keywords": ["chat", "assistant"],
    "change_types": ["new", "updated"]
  }
}
```

This matches:
- New OR updated servers
- With a name starting `io.github.anthropics/` OR `com.example/`
- Containing "chat" OR "assistant"

---

## Multiple Channels

Send to multiple destinations:

```json
{
  "name": "Multi-Channel Alerts",
  "filters": {},
  "channels": [
    {
      "type": "discord",
      "config": {
        "webhook_url": "https://discord.com/api/webhooks/ID/TOKEN"
      }
    },
    {
      "type": "slack",
      "config": {
        "slack_webhook_url": "https://hooks.slack.com/services/T000/B000/XXXX"
      }
    },
    {
      "type": "email",
      "config": {
        "email": "team@example.com",
        "digest": "hourly"
      }
    }
  ]
}
```

---

## Testing Your Subscription

To check that a webhook URL accepts deliveries, send it a test request. The endpoint needs an API key, so use the key of any subscription you already have (create a throwaway one first if you have none):

```bash
curl -X POST http://localhost:8080/api/v1/webhooks/test \
  -H "X-API-Key: $API_KEY" \
  -H "Content-Type: application/json" \
  -d '{"url": "https://your-server.example.com/webhooks/mcp"}'
```

The response is `{"status": "success", "status_code": 200}` when the URL answered. For a Discord webhook, you can also post to it directly with `curl -d '{"content":"test"}' -H "Content-Type: application/json" <webhook url>`.

`POST /api/v1/subscriptions/{id}/test` sends a real test message through every channel of the subscription and reports each channel's result.

---

## Managing Subscriptions

These commands use the subscription ID printed by `subscribe`.

### List All

```bash
mcp-notify-cli subscriptions list
```

### Show One

```bash
mcp-notify-cli subscriptions show <subscription-id>
```

### Pause

```bash
mcp-notify-cli subscriptions pause <subscription-id>
```

### Resume

```bash
mcp-notify-cli subscriptions resume <subscription-id>
```

### Delete

```bash
mcp-notify-cli subscriptions delete <subscription-id>
```

---

## Next Steps

- [Discord Setup](./discord-setup.md) - Detailed Discord configuration
- [Filter Strategies](./filter-strategies.md) - Advanced filtering
- [Webhooks](../api/webhooks.md) - Build integrations
