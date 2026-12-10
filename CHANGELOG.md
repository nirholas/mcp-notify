# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/).

## [Unreleased]

### Security

- `POST /api/v1/webhooks/test` requires an API key and refuses to contact non-http(s) URLs, internal host names, and loopback, private, link-local (cloud metadata) and other reserved addresses. The address is checked at connect time and on every redirect (at most three), so DNS rebinding and redirects cannot reach the server's own network. Without a key it was an open request relay.
- The webhook, Slack, Discord and Teams senders and subscription create and update use the same guard. `notifications.allow_private_targets: true` turns it off for deployments that notify internal services.
- The subscription routes answer an unknown id and a wrong key identically (401, `invalid API key`) and compare key hashes in constant time. An unknown id used to return 404, which revealed which ids exist.

### Fixed

- Email was on by default with no server, so a default install passed validation and then failed at delivery. `notifications.email.enabled` now defaults to `false` (`config.example.yaml`, the Helm chart and the docs agree), and turning it on without `smtp.host`, a valid `smtp.port` or a valid `smtp.from` stops the daemon at start with a message naming the key and its environment variable. The old rule (`required_if=Enabled true` on the SMTP fields) looked for `Enabled` on the wrong struct and never ran. Other cross-field settings are checked the same way: `telemetry.tracing.enabled` needs `endpoint`, `telemetry.metrics.port` may not equal `server.port`, and `log_level` must be `debug`, `info`, `warn` or `error`.
- Environment variables are honoured for every config key. Viper only read an override for keys that had a default or appeared in the file, so for example `MCP_WATCH_NOTIFICATIONS_EMAIL_SMTP_HOST` and a Kubernetes `MCP_WATCH_*` value for a key missing from the file were ignored, and only the SMTP password had a special case. Every key now reads `MCP_WATCH_<KEY_PATH>`, and `DATABASE_URL`, `REDIS_URL`, `PORT` and `MCP_WATCH_SMTP_{HOST,PORT,USERNAME,PASSWORD,FROM,TLS}` stay as aliases. `MCP_WATCH_SERVER_PORT` now wins over `PORT` (the platform variable used to beat everything, including an explicit setting).
- A config file the daemon cannot read or parse now stops it. It used to print a warning and run on defaults. Keys in the file that the daemon does not read are listed in a warning on start-up.
- The daemon accepts `--config <file>`. The Dockerfile and the docs passed it, and the daemon ignored every argument.
- Configuration docs named settings the daemon never read: `MCP_WATCH_MODE`, `MCP_WATCH_API_SECRET_KEY`, `API_SECRET_KEY`, `API_KEY`, `HOST`, `LOG_FORMAT`, `POLL_TIMEOUT`, `METRICS_PATH`, `DB_MAX_*`, unprefixed `LOG_LEVEL`, `POLL_INTERVAL`, `SMTP_HOST` and similar, `MCP_WATCH_METRICS_*` and `MCP_WATCH_TRACING_ENABLED` (`.env.example`), YAML keys such as `smtp_host`, `from_address`, `telemetry.enabled`, `prometheus_port` and `server.read_timeout`, `${VAR}` expansion inside the file, and the CLI key `watch_interval` (the file key is `default_watch_interval`). The self-hosting guide, deployment pages, configuration reference, README, `.env.example`, `llms-full.txt` and the Helm chart (ConfigMap and Deployment env names, the `api-secret-key` secret reference, unused `envFromSecrets`) now use the real names. Redis is described as optional and the false claim that replicas coordinate through it is gone. Tests in `internal/config` fail when a document names an environment variable the daemon does not read, when a YAML sample uses an unknown key or does not validate, and when the configuration reference omits a variable or key.
- Notification history was corrupt. `Dispatch` inserted every record with an empty id, so the second delivery for any subscription hit the primary key, was not recorded, and its later status update changed nothing. Each delivery now has its own row and one write with the final outcome.
- Failed notifications are retried. The retry queue, circuit breaker and batcher in the notifier were never called. Failed sends are now stored as `pending` with `next_retry` and sent again by a loop in the daemon (every 5s) with exponential backoff (5s doubling, cap 1h), then marked `dead_letter` after `notifications.delivery.max_retries` retries (default 5). The queue is the `notifications` table, so it survives a restart. The circuit breaker was also rewritten (an open breaker never reached half-open and successes never closed it) and now pauses a channel after `circuit_threshold` consecutive failures for `circuit_timeout`, then lets one probe through. Targets the server refuses and channel types with no sender are marked `failed` and not retried. New config: `notifications.delivery.{max_retries,retry_base_delay,circuit_threshold,circuit_timeout}`.
- Email digests are delivered. The scheduler's digest job only logged and the poller kept emailing every change to digest channels. Hourly, daily and weekly channels now receive one email per run with the window's changes that match the subscription's filters (the filter step was a pass-through), and the poller no longer sends them each change. The digest HTML template also failed to render for every digest (its `truncate` helper took its arguments in the wrong order), which is fixed.
- `digest` values other than `immediate`, `hourly`, `daily` and `weekly` are rejected with 400 on create and update. They used to be stored and then never sent.
- `GET /health` always reported the registry as unhealthy. The registry client probed `/health`, which the MCP Registry answers with 404; its health route is `/v0/health`.
- `mcp-notify-cli -o` defaulted to `table` on the command line, so `default_output` in the config file never applied. The flag now has no default: `-o` wins, then `default_output`, then `table`. An unknown format (`-o xml`) is an error instead of a table.
- Helm: an external database lost its password. The chart built `postgres://user@host:port/db` and dropped the password, so the daemon could not log in. The URL is now built from `externalDatabase.*` (host, port, username, database, new `sslmode`) and the password is read from `externalDatabase.existingSecret` into `DATABASE_PASSWORD`, which the URL refers to as `$(DATABASE_PASSWORD)`. The same applies to `externalRedis.existingSecret` and to the bundled PostgreSQL (it read `postgresql.auth.password`, which is empty when auto-generated; it now reads the subchart secret) and to the bundled Redis with auth on. No password is rendered into a ConfigMap. The bundled PostgreSQL and Redis host names were built from the chart's name instead of the release name, which only matched when the release name contained `mcp-notify`. A chart with no database configured fails to render with a message naming the settings, and `externalRedis.password` (which was ignored) is refused. `helm template` based tests are in `test/consistency/helm_test.go`.
- Several replicas on one database announced every change once per replica, because each ran its own poller, retry loop and digest scheduler. The replicas now elect a leader with a PostgreSQL session-level advisory lock (`pg_try_advisory_lock` on a dedicated connection, new package `internal/leader`). Only the leader runs the poller, the retry loop and the digest scheduler; every replica serves the API. The leader releases the lock on shutdown, a standby takes over within 5 seconds, and a replica that loses its connection stops its workers and competes again. The docs said to run a single instance and now say replicas are safe, with the one extra connection and the direct-connection (no transaction-mode pooler) requirement.
- The poller diffed against a snapshot kept in memory, so a restart (or, with replicas, a take-over) started a new baseline and the changes in between were never announced, and a replica that led twice could announce changes a second time. It now starts from the newest stored snapshot each time it begins to run. With an empty database the first poll is still a baseline.
- The digest scheduler builds its schedule each time it runs instead of once at construction, so starting it again does not double its jobs.

### Changed

- The goose files in `internal/db/migrations` are now the only description of the schema, and the daemon applies them on every start (with an advisory lock, so two daemons starting together take turns). It used to create its own tables with different rules, so a database built from the files rejected `dead_letter` notifications and `telegram` and `teams` channels. Migration `004` fixes the files and upgrades databases created by the old start-up code in place; a test compares an upgraded database with a fresh one column by column.
- `make migrate` and `make migrate-down` work. They called a `migrate` subcommand the daemon never had; they now run the `goose` command at the version pinned in `go.mod` against `DATABASE_URL`. New: `make migrate-status`. `make migrate-create` (now `scripts/migrate-create.sh`) writes the next number in the width the existing files use (`005_name.sql`, not goose's `00005_name.sql`, which sorted before `001`) and the goose template, and rejects names that are not lower case snake case.

### Removed

- The `digest_batches` and `digest_items` tables and the `subscriptions.last_digest_*` columns from migration `003`. No code used them (digests are sent from fixed time windows). Migration `004` drops them and its rollback recreates them empty.
- The daemon's hand-written `ensureTables`, and the test helpers `StartPostgresWithMigrations` and `RunMigrations`, whose body did nothing.
- Dead code in the notifier: `NotificationBatcher`, `DispatchBatch`, `DispatchBatchByChannel`, `DispatchWithCircuitBreaker`, the in-memory retry queue (`EnqueueRetry`, `GetRetryQueueSize`, `ClearRetryQueue`) and `ResetCircuitBreaker`. None was called by the daemon.
- Tests that only exercised themselves. `test/e2e/api_test.go` ran against a hand-written stand-in server and is now a suite against the real router, subscription manager, dispatcher and PostgreSQL (`test/helpers`). `test/integration/subscription_test.go` and `notification_test.go` tested an in-memory map and plain `http.Post` calls without importing any product code, and `test/mocks/webhook.go` only served them; all three are deleted. The CLI e2e tests that asserted `len(stdout) >= 0`, passed flags the CLI does not have (`--endpoint`, `--verbose`, `--quiet`) or marshalled their own struct are replaced with tests that check real output.

- `mcp-notify-cli subscriptions pause`, `resume` and `logs` called routes the daemon does not have. They now call `POST /subscriptions/{id}/pause`, `POST /subscriptions/{id}/resume` and `GET /subscriptions/{id}/notifications`, with end-to-end tests that run the built CLI against the real API and store.
- `GET /api/v1/changes` applies `namespace` and `keywords` (it silently ignored them, so `mcp-notify-cli changes --namespace/--keywords` returned unfiltered results). The CLI escapes the values it sends. `--namespace` means a namespace (`io.github.acme` matches `io.github.acme/...`) or a glob (`io.github.*`), the same in API and direct-registry modes, instead of a regular-expression prefix.
- `mcp-notify-cli subscribe --telegram` now requires `--telegram-bot-token`. The daemon has no bot token of its own, so a channel without one could never deliver.
- Channel URLs, secrets and bot tokens were being stored masked. `ChannelConfig` redacted itself when marshalled to JSON, so the database, the CLI's create request and the Go client all sent values such as `https://hooks.sl...abcde` and every real delivery went to a mangled URL. Marshalling is now faithful and redaction is applied only to channels served in API responses.
- The Go client matches the daemon. `SearchServers` called `/servers/search`, which does not exist; the daemon now searches on `GET /api/v1/servers?search=` (and takes `limit`) and the client uses it. `Stats` reads the fields the daemon sends (`changes_last_24h`, `active_subscriptions`, `server_count` and the rest), `ListServersResponse.TotalCount` reads `count`, `PauseSubscription` and `ResumeSubscription` return the whole subscription, `SubscriptionFilter` has `Servers` and `PackageTypes`, and `Server`, `Change` and `Channel` carry every field of the daemon's models. New `GetServerChanges`. The tests run the client against the real router and store.
- `GET /api/v1/servers/{name}` and `/servers/{name}/changes` could not find any server when the slash in its name was sent as `%2F`, which is how every client must send it. The name is now decoded.
- The dashboard's System Status card showed fixed text ("Registry Connection: Connected", "Poll Interval: 5 minutes"). It now reads `GET /health` and `GET /api/v1/stats` and shows the daemon, database and registry state, the last poll (overdue after three intervals) and the configured poll interval, with loading and error states. `GET /api/v1/stats` gained `poll_interval_seconds`, and the dashboard's nginx image and dev server proxy `/health`.
- Dashboard Slack channels stored their URL under `webhook_url`, a Discord field the Slack sender never reads, so they could not deliver. They now use `slack_webhook_url`.
- The dashboard said "Test notification sent" even when every channel failed. It now reads the per-channel results and shows the failure. Settings webhook testing goes through the daemon (`POST /api/v1/webhooks/test`) instead of a browser `fetch`, and treats a non-2xx answer from the receiver as a failure.
- The dashboard's Servers search is server-side (it sends `?search=`, which the daemon now honours), says it matches names, and shows loading and error states.
- Removed dashboard code that did nothing: the Settings "Notifications" tab (email digest and push toggles that were never saved or read) and three unused components and hooks (`ChannelConfig`, `NotificationPreview`, `src/hooks`).
- `npm test` (Vitest) runs in `web/dashboard` and pins the status, channel-field and test-result helpers.

- Registry client now reads the current MCP Registry response format. `mcp-notify-cli servers`, `changes` and `watch` printed empty server records, and `servers show` and the REST `/servers/{name}` handler could not find any server.
- `mcp-notify-mcp` no longer panics on startup (invalid `jsonschema` struct tags) and defaults to the official registry instead of a dead URL.
- Servers with several published versions appear once (latest version), and servers the registry marks deleted are dropped.
- "View in Registry" links in Slack, Teams, Telegram, email, RSS and webhook notifications pointed at pages that return 404; they now use the registry's per-server API URL.
- The CLI `--config` flag is honoured by every command.
- `GET`, `PUT`, `DELETE`, `pause`, `resume`, `test` and `notifications` on `/api/v1/subscriptions/{id}` returned 500 after authenticating (the handlers read the subscription from the request context with a key the middleware never set). They now serve the authenticated subscription.
- `GET /api/v1/subscriptions` no longer lists every subscription to unauthenticated callers. It requires an API key and returns only that key's subscription.
- `POST /api/v1/subscriptions/{id}/test` now sends a real message through each channel with the dispatcher's sender code and returns each channel's result. It used to mark every channel as sent without sending anything. The Go client's `TestSubscription` returns an error naming each channel that failed.
- `notifications.rss` (`enabled`, `items_per_feed`, `title`, `description`, `base_url`) is read by the RSS, Atom and JSON feeds. They were fixed to defaults before.
- `GET /api/v1/changes` applies its `server` and `type` filters, and a `server` filter without `since` returns that server's whole history (so `mcp-notify-cli servers history` works). An unknown `type` returns 400.
- The Go client reads `total` from the subscription list response.

### Changed

- `mcp-notify-cli servers search` asks the registry to match server names (about a second instead of downloading every server) and has a `--limit` flag. `servers list --limit` and `changes` fetch only what they need.
- The CLI and MCP server log warnings only.

### Added

- `examples/recent-servers` and `examples/webhook-receiver`, each with tests.
- Tutorial: Try it without a database. Corrected MCP server and CLI docs.
- Registry client tests, MCP server tests over an in-memory MCP transport, CLI tests.
- Router-level API tests, a Go client test file, and a test that fails when `api/openapi.yaml` and the router disagree about a route or its auth requirement.
- `api/openapi.yaml` rewritten from the handlers: it now documents every served route, the three accepted API key transports, per-channel test results and the 100 requests per minute limit.
- Documentation for the CLI, Go SDK, dashboard, architecture and contributing sections, written from the source. Documented CLI commands, flags, config keys and channel config keys match the code.

## [1.0.0] - 2026-02-11

### Added

- Initial release
