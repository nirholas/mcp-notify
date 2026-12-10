---
title: Configuration
description: Complete configuration reference for MCP Notify
icon: material/cog
---

# Configuration

MCP Notify is configured with a YAML file, environment variables, or both. A variable beats the file, which beats the default. The only command-line option is `--config <path>`. The [Configuration Reference](../deployment/configuration.md) lists every key with its variable and default.

## Configuration File

Create a `config.yaml` file:

```yaml
# Server configuration
server:
  host: "0.0.0.0"
  port: 8080
  cors:
    origins: ["*"]
    methods: ["GET", "POST", "PUT", "DELETE", "OPTIONS"]
    headers: ["*"]

# MCP Registry configuration
registry:
  url: "https://registry.modelcontextprotocol.io"
  poll_interval: 5m
  timeout: 30s
  retry_attempts: 3
  retry_delay: 5s
  user_agent: "MCP-Notify/1.0"

# Database configuration
database:
  # Required. Better supplied as MCP_WATCH_DATABASE_URL than written here.
  url: "postgres://user:pass@localhost:5432/mcpwatch?sslmode=disable"
  max_connections: 25
  max_idle_conns: 5
  conn_max_lifetime: 1h
  conn_max_idle_time: 30m

# Redis configuration (optional, for caching)
redis:
  url: "redis://localhost:6379/0"
  max_retries: 3
  pool_size: 10

# Notification channel defaults
notifications:
  # Refuse to send to loopback, private and link-local addresses (default).
  allow_private_targets: false

  # Retries of failed notifications and the per-channel circuit breaker
  delivery:
    max_retries: 5
    retry_base_delay: 5s
    circuit_threshold: 5
    circuit_timeout: 5m

  discord:
    enabled: true
    rate_limit: "30/min"
    retry_attempts: 3
  
  slack:
    enabled: true
    rate_limit: "30/min"
    retry_attempts: 3
  
  # Email is off by default. When enabled, smtp.host and smtp.from are required.
  email:
    enabled: true
    smtp:
      host: "smtp.example.com"
      port: 587
      username: "notifications@example.com"
      # The password is not written here: set MCP_WATCH_SMTP_PASSWORD
      from: "MCP Notify <notifications@example.com>"
      tls: true
  
  webhook:
    enabled: true
    timeout: 10s
    retry_attempts: 3

# Telemetry
telemetry:
  metrics:
    enabled: true
    port: 9090
  tracing:
    enabled: false
    endpoint: "otel-collector:4318"  # OTLP/HTTP, host:port, required when enabled
    sample_rate: 0.1

# Logging
log_level: "info"  # debug, info, warn, error
```

### Outbound targets

Webhook, Slack, Discord and Teams channels and `POST /api/v1/webhooks/test` send to URLs that subscribers supply. By default the daemon refuses URLs that are not `http` or `https`, internal host names, and addresses in loopback, private, link-local (including the cloud metadata address `169.254.169.254`) and other reserved ranges. The check is made on the address actually connected to, after DNS resolution, and on each redirect. Set `notifications.allow_private_targets: true` only if you deliberately notify services on your own network, such as an internal chat server. The environment variable is `MCP_WATCH_NOTIFICATIONS_ALLOW_PRIVATE_TARGETS`.

## Delivery retries and circuit breaker

A failed notification is stored as `pending` and sent again from the database, so retries survive a restart. The wait doubles from `retry_base_delay` (5s, 10s, 20s, 40s, 80s with the defaults) and is capped at one hour. After the first send and `max_retries` retries the notification is marked `dead_letter`. A channel that fails `circuit_threshold` times in a row is paused for `circuit_timeout`, then probed once. See [Notification flow](../architecture/notifications.md#retries).

## Environment Variables

Every key can be set from the environment. The variable is `MCP_WATCH_` plus the key path in capitals, with dots as underscores. A few common ones:

| Environment Variable | Config Path | Default |
|---------------------|-------------|---------|
| `MCP_WATCH_SERVER_HOST` | `server.host` | `0.0.0.0` |
| `MCP_WATCH_SERVER_PORT` | `server.port` | `8080` |
| `MCP_WATCH_DATABASE_URL` | `database.url` | - |
| `MCP_WATCH_REDIS_URL` | `redis.url` | - |
| `MCP_WATCH_REGISTRY_URL` | `registry.url` | Official registry |
| `MCP_WATCH_REGISTRY_POLL_INTERVAL` | `registry.poll_interval` | `5m` |
| `MCP_WATCH_LOG_LEVEL` | `log_level` | `info` |
| `MCP_WATCH_NOTIFICATIONS_EMAIL_ENABLED` | `notifications.email.enabled` | `false` |
| `MCP_WATCH_SMTP_HOST` | `notifications.email.smtp.host` | - |
| `MCP_WATCH_SMTP_PASSWORD` | `notifications.email.smtp.password` | - |

`MCP_WATCH_SMTP_HOST`, `_PORT`, `_USERNAME`, `_PASSWORD`, `_FROM` and `_TLS` are shorthand for `MCP_WATCH_NOTIFICATIONS_EMAIL_SMTP_*`. The full list is in the [Configuration Reference](../deployment/configuration.md).

### Railway/Heroku Compatibility

These standard environment variables are also supported, and the `MCP_WATCH_` name wins when both are set:

| Variable | Description |
|----------|-------------|
| `DATABASE_URL` | PostgreSQL connection string |
| `REDIS_URL` | Redis connection string |
| `PORT` | HTTP server port |

### Startup checks

The daemon refuses to start, and names the key and variable to fix, when `database.url` is empty, when email is enabled without `smtp.host` or `smtp.from`, when tracing is enabled without an endpoint, or when the metrics port equals the server port. Keys in the file that it does not read are listed on standard error and ignored.

## CLI Configuration

The CLI tool uses a separate configuration file at `~/.mcp-notify/config.yaml`:

```yaml
# API endpoint (for self-hosted)
api_endpoint: "http://localhost:8080"

# Subscription API key
api_key: "mcpw_<64 hex characters>"

# Registry URL used by watch, diff and servers
registry_url: "https://registry.modelcontextprotocol.io"

# Poll interval for watch
default_watch_interval: 5m

no_color: false
```

Set values with `mcp-notify-cli config set <key> <value>`. The CLI reads this file only. It does not read `MCP_WATCH_*` environment variables, and the `-o table|json|yaml` flag defaults to `table` on every run. See [CLI config](../cli/config.md).

## Poll Interval Recommendations

| Use Case | Recommended Interval |
|----------|---------------------|
| Development | `1m` |
| Production (active monitoring) | `5m` |
| Production (relaxed) | `15m` |
| Low-priority | `1h` |

!!! warning "Rate Limiting"
    Don't set poll intervals below 1 minute to avoid overloading the MCP Registry.

## Security Configuration

### TLS/HTTPS

For production, use a reverse proxy (nginx, Caddy) with TLS:

```yaml
# Example with Caddy
server:
  host: "127.0.0.1"  # Bind to localhost only
  port: 8080
```

### API Keys

API keys are automatically generated when creating subscriptions. They:

- Are prefixed with `mcp_` for identification
- Are stored as bcrypt hashes (never in plain text)
- Can be rotated via the API or dashboard

### Webhook Secrets

Outgoing webhooks support HMAC-SHA256 signatures:

```json
{
  "type": "webhook",
  "config": {
    "url": "https://your-server.com/webhook",
    "secret": "your-webhook-secret"
  }
}
```

The signature is sent in the `X-Signature-256` header.

## Next Steps

- [Deploy to production →](../deployment/index.md)
- [Set up notification channels →](../channels/index.md)
- [Configure the MCP Server →](../mcp-server/setup.md)
