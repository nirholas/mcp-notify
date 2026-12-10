---
title: Statistics
description: Service statistics endpoint
---

# Statistics API

```http
GET /api/v1/stats
```

No authentication is required.

```bash
curl http://localhost:8080/api/v1/stats
```

Replace `http://localhost:8080` with the URL of your own deployment.

## Response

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

| Field | Meaning |
|-------|---------|
| `total_subscriptions` | Subscriptions stored in the database |
| `active_subscriptions` | Subscriptions whose status is `active` |
| `total_changes` | Changes detected since the database was created |
| `changes_last_24h` | Changes detected in the last 24 hours |
| `total_notifications` | Notification delivery records |
| `last_poll_time` | When the poller last checked the registry |
| `server_count` | Servers seen in the latest registry snapshot |
| `poll_interval_seconds` | How often the daemon checks the registry (`registry.poll_interval`) |

Failures return 500 `{"error": "Failed to get stats"}`.
