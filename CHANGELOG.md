# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/).

## [Unreleased]

### Fixed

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
