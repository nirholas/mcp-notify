---
title: Your First Subscription
description: Create and configure your first notification subscription
icon: material/bell-ring
---

# Your First Subscription

This guide walks you through creating a subscription with filters, choosing notification channels, and managing your alerts.

## Understanding Subscriptions

A subscription consists of:

1. **Filters** - What changes you want to be notified about
2. **Channels** - Where to send notifications (Discord, Slack, etc.)
3. **Settings** - Digest frequency, notification limits, etc.

```mermaid
graph LR
    A[MCP Registry] --> B[Change Detection]
    B --> C{Filters}
    C -->|Match| D[Notification Dispatcher]
    C -->|No Match| E[Skip]
    D --> F[Discord]
    D --> G[Slack]
    D --> H[Email]
    D --> I[Webhook]
```

## Filter Options

### By Namespace

Filter servers by namespace pattern. The CLI takes one pattern (a `*` at the start or the end is allowed). The API accepts a list.

```bash
mcp-notify-cli subscribe \
  --discord-webhook "..." \
  --namespace "io.github.example/*"
```

### By Keywords

Match servers containing specific keywords in name or description:

```bash
mcp-notify-cli subscribe \
  --discord-webhook "..." \
  --filter "database,sql,postgres,mysql"
```

### By Change Type

Only notify for specific types of changes:

| Type | Description |
|------|-------------|
| `new` | New server added to registry |
| `updated` | Existing server was updated |
| `removed` | Server was removed from registry |

The CLI cannot set change types. Use the API:

```bash
curl -X POST http://localhost:8080/api/v1/subscriptions \
  -H "Content-Type: application/json" \
  -d '{
    "name": "New servers only",
    "filters": {"change_types": ["new"]},
    "channels": [{"type": "discord", "config": {"webhook_url": "..."}}]
  }'
```

### Combined Filters

Filters are combined with AND logic. See "Creating via API" below for a request that sets namespaces, keywords and change types together.

```bash
mcp-notify-cli subscribe \
  --discord-webhook "..." \
  --namespace "ai*" \
  --filter "llm,gpt"
```

This will notify you only when:

- Server is in the `ai` namespace, **AND**
- Server name/description contains "llm" or "gpt", **AND**
- Change type is "new" or "updated"

## Creating via API

For more control, use the REST API:

```bash
curl -X POST http://localhost:8080/api/v1/subscriptions \
  -H "Content-Type: application/json" \
  -d '{
    "name": "AI Tools Monitor",
    "description": "Track AI-related MCP servers",
    "filters": {
      "namespaces": ["ai", "ml"],
      "keywords": ["llm", "gpt", "claude", "openai"],
      "change_types": ["new", "updated"]
    },
    "channels": [
      {
        "type": "discord",
        "config": {
          "webhook_url": "https://discord.com/api/webhooks/..."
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
  }'
```

The response includes your API key for managing the subscription:

```json
{
  "id": "sub_abc123",
  "name": "AI Tools Monitor",
  "api_key": "mcpw_<64 hex characters>",
  "status": "active",
  "created_at": "2026-01-05T10:00:00Z"
}
```

!!! warning "Save Your API Key"
    The API key is only shown once. Store it securely!

## Managing Subscriptions

Management commands need the subscription's own API key: `mcp-notify-cli config set api_key mcpw_<64 hex characters>`.

### List Subscriptions

```bash
mcp-notify-cli subscriptions list
```

The list contains only the subscription that the key belongs to.

### View Details

```bash
mcp-notify-cli subscriptions show sub_abc123
```

### Pause/Resume

```bash
# Pause notifications
mcp-notify-cli subscriptions pause sub_abc123

# Resume notifications
mcp-notify-cli subscriptions resume sub_abc123
```

### Test Notification

Send a test notification to verify your setup:

```bash
curl -X POST http://localhost:8080/api/v1/subscriptions/sub_abc123/test \
  -H "X-API-Key: mcpw_<64 hex characters>"
```

The response lists the result or error for each channel.

### Delete

```bash
mcp-notify-cli subscriptions delete sub_abc123
```

## Digest Options

For email subscriptions, configure digest frequency:

| Frequency | Description |
|-----------|-------------|
| `immediate` | Send each change as it's detected |
| `hourly` | Batch changes every hour |
| `daily` | Daily summary at 9 AM UTC |
| `weekly` | Weekly summary on Sundays |

Set the digest in an email channel's config through the API (`"digest": "daily"`). The CLI cannot set it.

A digest channel gets one email per run with the changes of the last hour, day or week that match the subscription's filters, instead of one email per change. Other values are rejected with 400. See [Email notifications](../channels/email.md) for the fixed windows.

## Best Practices

!!! tip "Start Broad, Then Narrow"
    Start with fewer filters to see what's available, then add filters to reduce noise.

!!! tip "Use Multiple Channels"
    Set up immediate Discord notifications for critical alerts, and daily email digests for summaries.

!!! tip "Test Before Production"
    Always use the test command to verify your webhook is working.

## Next Steps

- [Explore all notification channels →](../channels/index.md)
- [Learn about the API →](../api/subscriptions.md)
- [Set up digest emails →](../channels/email.md)
