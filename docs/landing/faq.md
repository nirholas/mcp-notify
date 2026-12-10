# Frequently Asked Questions

## General

### What is MCP Notify?

MCP Notify is a monitoring and notification service for the Model Context Protocol (MCP) registry. It detects changes to MCP servers (new additions, updates, and removals) and delivers notifications through your preferred channels.

### Is MCP Notify free?

There is nothing to buy: you run MCP Notify yourself (the CLI and MCP server need no database; the daemon needs PostgreSQL). The repository contains no pricing and no hosted service. The source is public but the LICENSE file reserves all rights, so check it before reuse.

### How often does it check for changes?

By default, the registry is polled every 5 minutes. This is configurable in self-hosted deployments.

### What changes can it detect?

- **New servers**: When a server is added to the registry
- **Updates**: Version changes, description updates, package modifications
- **Removals**: When a server is removed from the registry

---

## Subscriptions

### How many subscriptions can I create?

There is no built-in subscription cap in the self-hosted daemon.

### Can I have multiple channels per subscription?

Yes! You can configure multiple notification channels for a single subscription for redundancy or different audiences.

### How do filters work?

Filters are combined with AND logic:
- A change must match ALL specified filter criteria
- Within a filter type (e.g., keywords), items are OR'd together

Example: `keywords: ["ai", "ml"]` + `change_types: ["new"]` = New servers with "ai" OR "ml" in their name/description.

### What are namespace patterns?

Namespaces are hierarchical identifiers for MCP servers. A pattern supports one `*` wildcard, at the start or the end:
- `io.github.user/*` - All servers from a specific user (prefix match)
- `*/filesystem` - Any server whose name ends in `/filesystem` (suffix match)
- `*` - Every server
- `io.github.user/my-server` - Exactly one server (no wildcard means exact match)

A `*` in the middle of a pattern is not expanded. Use `keywords` for looser matching.

### Can I pause notifications temporarily?

Yes! Use the pause and resume endpoints (or `mcp-notify-cli subscriptions pause <id>` and `resume <id>`). Paused subscriptions stop receiving notifications but aren't deleted.

---

## Notifications

### Why am I not receiving notifications?

Common reasons:
1. **Subscription is paused** - Check with `mcp-notify-cli subscriptions show <id>`
2. **Filters too strict** - Broaden your filters
3. **Channel misconfigured** - Use the test endpoint
4. **No matching changes** - Check the changes feed

### How do I test my notification setup?

To check that a webhook URL is reachable, post a test event to it directly. The examples in this FAQ use `http://localhost:8080`, the default address of a self-hosted daemon. Replace it with your own deployment's URL.
```bash
curl -X POST http://localhost:8080/api/v1/webhooks/test \
  -H "X-API-Key: $API_KEY" \
  -H "Content-Type: application/json" \
  -d '{"url": "https://example.com/hook"}'
```

The response is `{"status":"success","status_code":200}` or `{"status":"error","error":"..."}`. To test a whole subscription, `POST /api/v1/subscriptions/{id}/test` sends a real test message through each of its channels and reports each channel's result. The daemon refuses to send to loopback, private or link-local addresses unless `notifications.allow_private_targets` is on.

### What's the notification payload format?

Webhooks receive JSON:
```json
{
  "event_type": "server.updated",
  "event_id": "...",
  "timestamp": "2024-01-15T12:00:00Z",
  "server": {"name": "...", "version": "...", "previous_version": "..."},
  "changes": [{"field": "version", "old_value": "1.0.0", "new_value": "1.1.0"}],
  "registry_url": "..."
}
```

`event_type` is `server.new`, `server.updated` or `server.removed`. The full shape is in [docs/api/webhooks.md](../api/webhooks.md).

### How do I verify webhook signatures?

When the channel has a `secret`, each request carries an `X-Signature-256` header (also sent as `X-Hub-Signature-256`) with `sha256=` followed by the hex HMAC-SHA256 of the raw request body:
```python
import hmac
import hashlib

expected = hmac.new(secret, raw_body, hashlib.sha256).hexdigest()
is_valid = hmac.compare_digest(signature, f"sha256={expected}")
```

### What happens if a notification fails?

Each sender retries a few times right away (webhooks default to 3 attempts, 2 seconds times the attempt number apart). If it still fails, the notification is stored as `pending` and the daemon sends it again with exponential backoff starting at 5 seconds (5s, 10s, 20s, 40s, 80s, capped at one hour). After the first send and 5 retries it is recorded with status `dead_letter`. The retry queue is the `notifications` table, so it survives a restart. A channel that fails 5 times in a row is paused for 5 minutes, then probed once. A target the server refuses to contact, such as an internal address, is marked `failed` and not retried. The limits are set under `notifications.delivery`.

### Can I get digest notifications instead of immediate?

Yes! The email channel has a `digest` field:
- `immediate` - Send instantly (default)
- `hourly` - Aggregate per hour (at minute 0)
- `daily` - Daily summary at 09:00 UTC
- `weekly` - Weekly summary on Sunday at 09:00 UTC

A digest is one email with the matching changes of the last hour, day or week. Other values are rejected with 400.

---

## Self-Hosting

### What are the system requirements?

Required:
- PostgreSQL (the daemon applies its migrations on startup)

Optional:
- Redis, used as a cache. If `MCP_WATCH_REDIS_URL` is unset or unreachable, the daemon logs a warning and continues without it.

The repository does not publish CPU or memory sizing figures.

### How do I upgrade?

Docker Compose:
```bash
docker compose pull
docker compose up -d
```

Kubernetes (from a clone of this repo):
```bash
helm upgrade mcp-notify ./deploy/helm/mcp-notify --namespace mcp-notify --values values.yaml
```

### How do I backup my data?

Database backup:
```bash
pg_dump -U <db-user> <db-name> > backup.sql
```

The bundled `docker-compose.yaml` uses user `mcp` and database `mcp_watch`. Redis only holds a cache and doesn't need backup.

### How do I run database migrations?

You do not have to. On every start the daemon applies the goose files in `internal/db/migrations`, and a database created by an older version is upgraded in place. The daemon has no `migrate` subcommand. To apply, check or roll back migrations from a checkout, set `DATABASE_URL` and run `make migrate`, `make migrate-status` or `make migrate-down`. See [Database](../architecture/database.md).

---

## API

### How do I get an API key?

An API key is returned when you create a subscription. The base URL below is the default address of a self-hosted daemon. Replace it with your own deployment's URL.
```bash
curl -X POST http://localhost:8080/api/v1/subscriptions \
  -H "Content-Type: application/json" \
  -d '{"name": "My Sub", "filters": {}, "channels": [{"type": "webhook", "config": {"url": "https://example.com/hook"}}]}'

# Response includes api_key field
```

**Important**: The key is only shown once!

### What are the rate limits?

There are no tiers. The daemon limits every client IP address to 100 requests per minute across the whole API.

### Can I regenerate my API key?

Not through the API. The server has no key-regeneration endpoint. If a key is lost or leaked, delete the subscription and create a new one.

### Is there an SDK?

Official SDKs:
- Go: `github.com/nirholas/mcp-notify/pkg/client`

Community contributions for JavaScript and Python clients are welcome! The REST API and OpenAPI spec make it easy to generate clients in any language.

---

## Security

### Is my data secure?

Yes:
- API keys are stored as SHA-256 hashes, with only the last 4 characters kept as a hint
- Channel URLs and secrets are masked in API responses
- Terminate TLS in front of the daemon (a reverse proxy or ingress) so keys are not sent in clear text

### Can someone subscribe to my notifications?

Not on that subscription's data. Reading, changing, pausing or deleting a subscription needs its own API key. Be aware that `GET /api/v1/subscriptions` and `POST /api/v1/subscriptions` need no key and the list shows every subscription on the instance with its channel URLs and secrets masked, so restrict those routes at your reverse proxy if the instance is public.

### How do I report a security issue?

Open a private report at [github.com/nirholas/mcp-notify/security/advisories/new](https://github.com/nirholas/mcp-notify/security/advisories/new). Please don't open public issues for security vulnerabilities.

---

## Troubleshooting

### Error: "Subscription not found"

- Check the subscription ID
- Verify you're using the key that was returned when this subscription was created
- The subscription may have been deleted

### Error: "Rate limit exceeded"

The daemon allows 100 requests per minute per IP. Wait for the window to reset and check the `X-RateLimit-Reset` and `Retry-After` response headers for timing.

### Error: "Invalid webhook URL"

Ensure your URL:
- Is reachable from the machine running the daemon
- Responds to POST requests
- Returns 2xx status

### Error: "Channel delivery failed"

Check channel-specific issues:
- Discord: Webhook URL still valid?
- Slack: App still has permissions?
- Email: Check spam folder
- Webhook: Server responding correctly?

### Where can I get help?

- Documentation: [docs/](../index.md)
- GitHub Issues: [github.com/nirholas/mcp-notify/issues](https://github.com/nirholas/mcp-notify/issues)
- X (Twitter): [@nichxbt](https://x.com/nichxbt)
