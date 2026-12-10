---
title: Database Schema
description: The PostgreSQL tables MCP Notify uses and how they are created
icon: material/database
---

# Database Schema

MCP Notify stores everything in PostgreSQL. Redis is optional and holds no data the daemon needs to start.

## How the schema is managed

The goose files in `internal/db/migrations` are the only description of the schema. The daemon applies them itself on every start, so a normal deployment needs no separate migration step. The command line applies the same files:

```bash
export DATABASE_URL="postgres://user:pass@host:5432/mcp_watch?sslmode=disable"
make migrate          # apply pending files
make migrate-status   # show what has been applied
make migrate-down     # roll back the last file
```

The Makefile runs the `goose` command at the version pinned in `go.mod`, so nothing has to be installed. Applied files are recorded in the `goose_db_version` table, and the daemon takes a PostgreSQL advisory lock while it migrates, so two daemons that start together take turns. Run migrations over a direct connection, not through a transaction-pooling PgBouncer, because the lock is held for the whole session.

A database that an earlier version of the daemon created (it used to build its own tables on start-up, with looser rules, and recorded no version) is adopted by the first start of this version. File `001` only creates what is missing, and file `004` brings the constraints, foreign keys, column rules and index names in line with a fresh database. A test compares the two schemas column by column, so they cannot drift apart again.

| File | What it does |
|------|--------------|
| `001_initial_schema.sql` | The five tables |
| `002_add_indexes.sql` | Indexes |
| `003_add_digest_tracking.sql` | Digest bookkeeping tables that no code used. Removed again by `004` |
| `004_align_schema_with_the_daemon.sql` | Allows `dead_letter` notifications and the `telegram` and `teams` channel types, aligns databases from the old start-up code, drops the unused digest tables |

To change the schema, add a file with `make migrate-create name=add_something` (it takes the next number, in the same width as the existing files, and writes the goose template), write the `Up` and `Down` sections, and run `go test ./internal/db/`. The tests apply every file, roll all of them back and apply them again.

## Tables

| Table | Written by | Purpose |
|-------|------------|---------|
| `snapshots` | poller, every poll | The full server map (`servers_data` JSONB), its hash and server count. Deleted after 30 days |
| `changes` | poller | One row per detected new, updated or removed server, with the new and previous server data and the field-level diff |
| `subscriptions` | API | A named filter (`filters` JSONB), a status (`active`, `paused`), the API key hash and its last four characters, and notification counters |
| `channels` | API | One row per delivery target for a subscription. `type` is the channel type and `config` is JSONB. Rows carry success and failure counters and the last error |
| `notifications` | dispatcher | One row per notification: `pending` while a retry is due, then `sent`, `failed` or `dead_letter`, with attempts, error and timestamps |

### Relationships

```mermaid
erDiagram
    snapshots ||--o{ changes : "snapshot_id (set null)"
    subscriptions ||--o{ channels : "subscription_id (cascade)"
    subscriptions ||--o{ notifications : "subscription_id (cascade)"
    channels ||--o{ notifications : "channel_id (cascade)"
    changes ||--o{ notifications : "change_id (set null)"
```

Deleting a subscription removes its channels and notifications.

### Columns that matter

`subscriptions`: `id`, `name`, `description`, `filters`, `status`, `api_key_hash`, `api_key_hint`, `notification_count`, `last_reset`, `last_notified`, `created_at`, `updated_at`.

`channels`: `id`, `subscription_id`, `type`, `config`, `enabled`, `success_count`, `failure_count`, `last_success`, `last_failure`, `last_error`, `created_at`.

`notifications`: `id`, `subscription_id`, `channel_id`, `change_id`, `status`, `attempts`, `next_retry`, `sent_at`, `error`, `created_at`.

`changes`: `id`, `snapshot_id`, `server_name`, `change_type`, `previous_version`, `new_version`, `field_changes`, `server_data`, `previous_server_data`, `detected_at`, `created_at`.

### Indexes

Snapshots by `timestamp` and `hash`. Changes by `detected_at`, `server_name`, `change_type` and `snapshot_id`, plus a GIN index on `field_changes`. Subscriptions by `status`, `api_key_hash` and `created_at`, plus a GIN index on `filters`. Channels by `subscription_id`, `type` and `enabled`, plus a GIN index on `config`. Notifications by `status`, `subscription_id`, `channel_id`, `change_id` and `created_at`, and a partial index on `(status, next_retry)` for pending rows, which is what the retry loop reads. `002_add_indexes.sql` has the exact definitions.

## Secrets

The API key itself is never stored. Only `api_key_hash` (SHA-256) and `api_key_hint` exist. Channel `config` holds the webhook URLs, bot tokens and email addresses you supplied, so treat the database as sensitive.

## Redis

When `redis.url` is set the daemon connects to it and passes the cache to the API, poller and subscription manager. The cache type offers a snapshot cache and rate-limit counters, but the current poller and router do not call them. Running without Redis changes nothing observable.
