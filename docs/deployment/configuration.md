---
title: Configuration Reference
description: Every MCP Notify setting, its environment variable and its default
icon: material/cog
---

# Configuration Reference

The daemon (`mcp-notify`) reads settings from three places. A later one beats an earlier one:

1. Built-in defaults
2. A YAML file: `--config <path>`, otherwise `config.yaml` in the working directory, `/app/`, `/etc/mcp-notify/` or `~/.mcp-notify/`
3. Environment variables

There is no other command-line option. The container image runs `mcp-notify --config /app/config.yaml`, which is `config.example.yaml` from this repository.

## Environment variable names

Every key has a variable named `MCP_WATCH_` plus the key path in capitals with dots as underscores: `registry.poll_interval` is `MCP_WATCH_REGISTRY_POLL_INTERVAL`. The tables below list each one. A few keys have a second, shorter name:

- `DATABASE_URL`, `REDIS_URL` and `PORT`, which Railway, Heroku and similar platforms inject. The `MCP_WATCH_` name wins if both are set.
- `MCP_WATCH_SMTP_HOST`, `_PORT`, `_USERNAME`, `_PASSWORD`, `_FROM` and `_TLS`, shorthand for the `MCP_WATCH_NOTIFICATIONS_EMAIL_SMTP_*` names.

Two variables sit outside the config keys: `MCP_WATCH_ENV` (anything but `production` selects development behaviour) and, for `mcp-notify-mcp`, `MCP_WATCH_REGISTRY_URL`.

The YAML file does not expand `${VAR}`. Keep secrets out of it and supply them through the environment.

## Checks at startup

The daemon stops with a message naming the key and the variable that sets it when:

- `database.url` is empty.
- Email is enabled without `smtp.host` or a valid `smtp.from`, or with a port outside 1 to 65535.
- Tracing is enabled without `telemetry.tracing.endpoint`.
- `telemetry.metrics.port` equals `server.port` while metrics are on.
- `log_level` is not `debug`, `info`, `warn` or `error`.
- An explicit `--config` file cannot be read, or any config file cannot be parsed.

Keys in the file that the daemon does not read are reported on standard error and ignored, which catches misspellings.

Email is off until you turn it on. A notification for a channel whose type is disabled has no sender and fails with `no sender registered for channel type`.

## Server

| Key | Environment variable | Default | Description |
|-----|----------------------|---------|-------------|
| `server.host` | `MCP_WATCH_SERVER_HOST` | `0.0.0.0` | Address the HTTP API binds to |
| `server.port` | `MCP_WATCH_SERVER_PORT` (alias `PORT`) | `8080` | HTTP API port |
| `server.cors.origins` | `MCP_WATCH_SERVER_CORS_ORIGINS` | `*` | Allowed CORS origins, comma separated in the variable |
| `server.cors.methods` | `MCP_WATCH_SERVER_CORS_METHODS` | `GET,POST,PUT,DELETE,OPTIONS` | Allowed CORS methods |
| `server.cors.headers` | `MCP_WATCH_SERVER_CORS_HEADERS` | `*` | Allowed CORS request headers |
| `server.cors.credentials` | `MCP_WATCH_SERVER_CORS_CREDENTIALS` | `false` | Allow credentialed CORS requests |

## Registry

| Key | Environment variable | Default | Description |
|-----|----------------------|---------|-------------|
| `registry.url` | `MCP_WATCH_REGISTRY_URL` | `https://registry.modelcontextprotocol.io` | MCP Registry to poll |
| `registry.poll_interval` | `MCP_WATCH_REGISTRY_POLL_INTERVAL` | `5m` | Time between polls, at least `30s` |
| `registry.timeout` | `MCP_WATCH_REGISTRY_TIMEOUT` | `30s` | Request timeout, at least `5s` |
| `registry.retry_attempts` | `MCP_WATCH_REGISTRY_RETRY_ATTEMPTS` | `3` | Retries of a failed registry request, 0 to 10 |
| `registry.retry_delay` | `MCP_WATCH_REGISTRY_RETRY_DELAY` | `5s` | Wait between those retries |
| `registry.user_agent` | `MCP_WATCH_REGISTRY_USER_AGENT` | `MCP-Notify/1.0` | `User-Agent` sent to the registry |

## Database

| Key | Environment variable | Default | Description |
|-----|----------------------|---------|-------------|
| `database.url` | `MCP_WATCH_DATABASE_URL` (alias `DATABASE_URL`) | none, required | PostgreSQL connection string |
| `database.max_connections` | `MCP_WATCH_DATABASE_MAX_CONNECTIONS` | `25` | Pool size, 1 to 100 |
| `database.max_idle_conns` | `MCP_WATCH_DATABASE_MAX_IDLE_CONNS` | `5` | Idle connections kept open |
| `database.conn_max_lifetime` | `MCP_WATCH_DATABASE_CONN_MAX_LIFETIME` | `1h` | Longest a connection is reused |
| `database.conn_max_idle_time` | `MCP_WATCH_DATABASE_CONN_MAX_IDLE_TIME` | `30m` | Longest a connection sits idle |

## Redis

| Key | Environment variable | Default | Description |
|-----|----------------------|---------|-------------|
| `redis.url` | `MCP_WATCH_REDIS_URL` (alias `REDIS_URL`) | none | Redis connection string. Without it the daemon runs without a cache |
| `redis.max_retries` | `MCP_WATCH_REDIS_MAX_RETRIES` | `3` | Retries of a failed command |
| `redis.dial_timeout` | `MCP_WATCH_REDIS_DIAL_TIMEOUT` | `5s` | Connect timeout |
| `redis.read_timeout` | `MCP_WATCH_REDIS_READ_TIMEOUT` | `3s` | Read timeout |
| `redis.write_timeout` | `MCP_WATCH_REDIS_WRITE_TIMEOUT` | `3s` | Write timeout |
| `redis.pool_size` | `MCP_WATCH_REDIS_POOL_SIZE` | `10` | Connection pool size |

## Notifications

| Key | Environment variable | Default | Description |
|-----|----------------------|---------|-------------|
| `notifications.allow_private_targets` | `MCP_WATCH_NOTIFICATIONS_ALLOW_PRIVATE_TARGETS` | `false` | Let webhook, Slack, Discord and Teams channels reach loopback, private and link-local addresses |
| `notifications.delivery.max_retries` | `MCP_WATCH_NOTIFICATIONS_DELIVERY_MAX_RETRIES` | `5` | Retries before a notification is marked `dead_letter` |
| `notifications.delivery.retry_base_delay` | `MCP_WATCH_NOTIFICATIONS_DELIVERY_RETRY_BASE_DELAY` | `5s` | Wait before the first retry, doubling each time |
| `notifications.delivery.circuit_threshold` | `MCP_WATCH_NOTIFICATIONS_DELIVERY_CIRCUIT_THRESHOLD` | `5` | Consecutive failures that pause a channel |
| `notifications.delivery.circuit_timeout` | `MCP_WATCH_NOTIFICATIONS_DELIVERY_CIRCUIT_TIMEOUT` | `5m` | How long a paused channel waits before one probe |
| `notifications.discord.enabled` | `MCP_WATCH_NOTIFICATIONS_DISCORD_ENABLED` | `true` | Discord channel |
| `notifications.discord.rate_limit` | `MCP_WATCH_NOTIFICATIONS_DISCORD_RATE_LIMIT` | `30/min` | Discord send rate |
| `notifications.discord.retry_attempts` | `MCP_WATCH_NOTIFICATIONS_DISCORD_RETRY_ATTEMPTS` | `3` | Discord retry setting |
| `notifications.discord.retry_delay` | `MCP_WATCH_NOTIFICATIONS_DISCORD_RETRY_DELAY` | `1s` | Discord retry delay |
| `notifications.slack.enabled` | `MCP_WATCH_NOTIFICATIONS_SLACK_ENABLED` | `true` | Slack channel |
| `notifications.slack.rate_limit` | `MCP_WATCH_NOTIFICATIONS_SLACK_RATE_LIMIT` | `30/min` | Slack send rate |
| `notifications.slack.retry_attempts` | `MCP_WATCH_NOTIFICATIONS_SLACK_RETRY_ATTEMPTS` | `3` | Slack retry setting |
| `notifications.slack.retry_delay` | `MCP_WATCH_NOTIFICATIONS_SLACK_RETRY_DELAY` | `1s` | Slack retry delay |
| `notifications.webhook.enabled` | `MCP_WATCH_NOTIFICATIONS_WEBHOOK_ENABLED` | `true` | Webhook channel |
| `notifications.webhook.timeout` | `MCP_WATCH_NOTIFICATIONS_WEBHOOK_TIMEOUT` | `10s` | Webhook request timeout |
| `notifications.webhook.retry_attempts` | `MCP_WATCH_NOTIFICATIONS_WEBHOOK_RETRY_ATTEMPTS` | `3` | Webhook retry setting |
| `notifications.webhook.retry_delay` | `MCP_WATCH_NOTIFICATIONS_WEBHOOK_RETRY_DELAY` | `2s` | Webhook retry delay |
| `notifications.webhook.max_body_size` | `MCP_WATCH_NOTIFICATIONS_WEBHOOK_MAX_BODY_SIZE` | `1048576` | Largest response body read, in bytes |
| `notifications.rss.enabled` | `MCP_WATCH_NOTIFICATIONS_RSS_ENABLED` | `true` | RSS and Atom feeds |
| `notifications.rss.items_per_feed` | `MCP_WATCH_NOTIFICATIONS_RSS_ITEMS_PER_FEED` | `100` | Entries per feed |
| `notifications.rss.title` | `MCP_WATCH_NOTIFICATIONS_RSS_TITLE` | `MCP Registry Changes` | Feed title |
| `notifications.rss.description` | `MCP_WATCH_NOTIFICATIONS_RSS_DESCRIPTION` | `Recent changes in the MCP Registry` | Feed description |
| `notifications.rss.base_url` | `MCP_WATCH_NOTIFICATIONS_RSS_BASE_URL` | none | Public base URL used in feed links |

## Email

| Key | Environment variable | Default | Description |
|-----|----------------------|---------|-------------|
| `notifications.email.enabled` | `MCP_WATCH_NOTIFICATIONS_EMAIL_ENABLED` | `false` | Turns the email channel on. Needs `smtp.host` and `smtp.from` |
| `notifications.email.smtp.host` | `MCP_WATCH_NOTIFICATIONS_EMAIL_SMTP_HOST` (alias `MCP_WATCH_SMTP_HOST`) | none | SMTP server, required when email is enabled |
| `notifications.email.smtp.port` | `MCP_WATCH_NOTIFICATIONS_EMAIL_SMTP_PORT` (alias `MCP_WATCH_SMTP_PORT`) | `587` | SMTP port, 1 to 65535 |
| `notifications.email.smtp.username` | `MCP_WATCH_NOTIFICATIONS_EMAIL_SMTP_USERNAME` (alias `MCP_WATCH_SMTP_USERNAME`) | none | SMTP login |
| `notifications.email.smtp.password` | `MCP_WATCH_NOTIFICATIONS_EMAIL_SMTP_PASSWORD` (alias `MCP_WATCH_SMTP_PASSWORD`) | none | SMTP password |
| `notifications.email.smtp.from` | `MCP_WATCH_NOTIFICATIONS_EMAIL_SMTP_FROM` (alias `MCP_WATCH_SMTP_FROM`) | none | Sender, required when email is enabled. `a@example.com` or `Name <a@example.com>` |
| `notifications.email.smtp.tls` | `MCP_WATCH_NOTIFICATIONS_EMAIL_SMTP_TLS` (alias `MCP_WATCH_SMTP_TLS`) | `true` | Use TLS |
| `notifications.email.retry_attempts` | `MCP_WATCH_NOTIFICATIONS_EMAIL_RETRY_ATTEMPTS` | `3` | Email retry setting |
| `notifications.email.retry_delay` | `MCP_WATCH_NOTIFICATIONS_EMAIL_RETRY_DELAY` | `5s` | Email retry delay |

## Telemetry and logging

| Key | Environment variable | Default | Description |
|-----|----------------------|---------|-------------|
| `telemetry.metrics.enabled` | `MCP_WATCH_TELEMETRY_METRICS_ENABLED` | `true` | Serve Prometheus metrics |
| `telemetry.metrics.port` | `MCP_WATCH_TELEMETRY_METRICS_PORT` | `9090` | Metrics port. It listens apart from the API, so it must differ from `server.port` |
| `telemetry.tracing.enabled` | `MCP_WATCH_TELEMETRY_TRACING_ENABLED` | `false` | Export OpenTelemetry traces. Needs `telemetry.tracing.endpoint` |
| `telemetry.tracing.endpoint` | `MCP_WATCH_TELEMETRY_TRACING_ENDPOINT` | none | OTLP/HTTP collector as `host:port`, for example `otel-collector:4318` |
| `telemetry.tracing.service_name` | `MCP_WATCH_TELEMETRY_TRACING_SERVICE_NAME` | `mcp-notify` | Service name on spans |
| `telemetry.tracing.sample_rate` | `MCP_WATCH_TELEMETRY_TRACING_SAMPLE_RATE` | `0.1` | Fraction of traces kept, 0 to 1 |
| `log_level` | `MCP_WATCH_LOG_LEVEL` | `info` | `debug`, `info`, `warn` or `error` |

## Example

[`config.example.yaml`](https://github.com/nirholas/mcp-notify/blob/main/config.example.yaml) is a complete file with every default written out. For guidance on choosing values see [Configuration](../getting-started/configuration.md).
