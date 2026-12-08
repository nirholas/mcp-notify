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

### Changed

- `mcp-notify-cli servers search` asks the registry to match server names (about a second instead of downloading every server) and has a `--limit` flag. `servers list --limit` and `changes` fetch only what they need.
- The CLI and MCP server log warnings only.

### Added

- `examples/recent-servers` and `examples/webhook-receiver`, each with tests.
- Tutorial: Try it without a database. Corrected MCP server and CLI docs.
- Registry client tests, MCP server tests over an in-memory MCP transport, CLI tests.

## [1.0.0] - 2026-02-11

### Added

- Initial release
