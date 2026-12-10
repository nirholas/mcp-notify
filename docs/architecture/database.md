---
title: Database Schema
description: The PostgreSQL tables MCP Notify uses and how they are created
icon: material/database
---

# Database Schema

MCP Notify stores everything in PostgreSQL. Redis is optional and holds no data the daemon needs to start.

## How the tables get created

There are two paths, and they are not identical.

- **The daemon.** On every start, `PostgresDB.Migrate` runs `ensureTables`, which executes `CREATE TABLE IF NOT EXISTS` and `CREATE INDEX IF NOT EXISTS` for the five tables below. It never alters an existing table.
- **The goose files.** `internal/db/migrations/001_initial_schema.sql`, `002_add_indexes.sql` and `003_add_digest_tracking.sql` are for running migrations yourself with `goose -dir internal/db/migrations postgres "$DATABASE_URL" up`. They add CHECK constraints the daemon's own tables do not have, and the third file adds `digest_batches` and `digest_items`, which no Go code reads or writes yet.

Pick one path per database. The `channels.type` CHECK constraint in `001_initial_schema.sql` allows only `discord`, `slack`, `email`, `webhook` and `rss`. It does not include `telegram` or `teams`, so a database built from the goose files rejects channels of those two types. Use the daemon's own table creation if you need them.

## Tables

| Table | Written by | Purpose |
|-------|------------|---------|
| `snapshots` | poller, every poll | The full server map (`servers_data` JSONB), its hash and server count. Deleted after 30 days |
| `changes` | poller | One row per detected new, updated or removed server, with the new and previous server data and the field-level diff |
| `subscriptions` | API | A named filter (`filters` JSONB), a status (`active`, `paused`), the API key hash and its last four characters, and notification counters |
| `channels` | API | One row per delivery target for a subscription. `type` is the channel type and `config` is JSONB. Rows carry success and failure counters and the last error |
| `notifications` | dispatcher | One row per delivery attempt: `pending`, then `sent` or `failed`, with attempts, error and timestamps |

### Relationships

```mermaid
erDiagram
    snapshots ||--o{ changes : "snapshot_id"
    subscriptions ||--o{ channels : "subscription_id (cascade)"
    subscriptions ||--o{ notifications : "subscription_id (cascade)"
    channels ||--o{ notifications : "channel_id (cascade)"
    changes ||--o{ notifications : "change_id"
```

Deleting a subscription removes its channels and notifications.

### Columns that matter

`subscriptions`: `id`, `name`, `description`, `filters`, `status`, `api_key_hash`, `api_key_hint`, `notification_count`, `last_reset`, `last_notified`, `created_at`, `updated_at`.

`channels`: `id`, `subscription_id`, `type`, `config`, `enabled`, `success_count`, `failure_count`, `last_success`, `last_failure`, `last_error`, `created_at`.

`notifications`: `id`, `subscription_id`, `channel_id`, `change_id`, `status`, `attempts`, `next_retry`, `sent_at`, `error`, `created_at`.

`changes`: `id`, `snapshot_id`, `server_name`, `change_type`, `previous_version`, `new_version`, `field_changes`, `server_data`, `previous_server_data`, `detected_at`, `created_at`.

### Indexes

`snapshots(timestamp DESC)`, `changes(detected_at DESC)`, `changes(server_name)`, `subscriptions(status)`, `subscriptions(api_key_hash)`, `channels(subscription_id)`, `notifications(status)` and `notifications(subscription_id)`.

## Secrets

The API key itself is never stored. Only `api_key_hash` (SHA-256) and `api_key_hint` exist. Channel `config` holds the webhook URLs, bot tokens and email addresses you supplied, so treat the database as sensitive.

## Redis

When `redis.url` is set the daemon connects to it and passes the cache to the API, poller and subscription manager. The cache type offers a snapshot cache and rate-limit counters, but the current poller and router do not call them. Running without Redis changes nothing observable.
