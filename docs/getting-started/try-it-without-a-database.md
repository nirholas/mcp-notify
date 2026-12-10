---
title: Try it without a database
description: Watch the MCP Registry from your terminal, query it from an AI assistant and receive signed webhooks in minutes. No PostgreSQL, Redis or Docker needed.
---

# Try it without a database

The full daemon (`mcp-notify`) stores subscriptions in PostgreSQL. Everything on this
page works without it: it talks straight to the official MCP Registry at
`https://registry.modelcontextprotocol.io`. You need Go 1.26 or newer.

## 1. Ask the registry what changed

```bash
go install github.com/nirholas/mcp-notify/cmd/mcp-notify-cli@latest

# Servers published or updated in the last 6 hours
mcp-notify-cli changes --since 6h --limit 10

# Narrow it down (the CLI's --keywords flag is not applied yet, so filter the JSON)
mcp-notify-cli -o json changes --since 24h --limit 100 \
  | jq '.[] | select(.server_name | test("database|sql"))'

# Look something up
mcp-notify-cli servers search filesystem --limit 5
mcp-notify-cli servers show ac.compare/air-conditioners
mcp-notify-cli -o json servers list --limit 3
```

`changes` prints a note that it could not reach a local API and falls back to "direct
registry access". That is expected when no daemon is running: the CLI asks the registry
for servers updated since the cutoff.

## 2. Watch for changes as they land

```bash
mcp-notify-cli watch --interval 15m --filter "agent,memory"
```

`watch` snapshots the registry, polls on the interval (minimum 30 seconds) and prints
each new, updated or removed server that matches the filter. Stop it with Ctrl+C.

Each poll reads the whole registry (about 85,000 servers in 850 requests as of December
2026), so pick a patient interval such as `15m` and leave short intervals to the daemon.

## 3. Run the runnable example

[`examples/recent-servers`](https://github.com/nirholas/mcp-notify/tree/main/examples/recent-servers)
is the same query as a 100-line Go program built on the client the daemon uses:

```bash
git clone https://github.com/nirholas/mcp-notify.git
cd mcp-notify
go run ./examples/recent-servers --since 3h --keyword ai --limit 5
```

Output, newest first (`new` means first published inside the window):

```text
new      io.github.svetlovtech/capsa                        0.3.5        2026-12-08T07:41:32Z
new      ai.kolbo/kolbo                                     1.154.0      2026-12-08T07:40:20Z
```

## 4. Give an AI assistant the registry

`mcp-notify-mcp` is an MCP server (stdio) with the tools `search_servers`, `get_server`,
`list_servers` and `get_stats`. See [MCP server setup](../mcp-server/setup.md) for the
Claude Desktop configuration and a one-command smoke test.

```bash
go install github.com/nirholas/mcp-notify/cmd/mcp-notify-mcp@latest
```

## 5. Receive signed webhooks

When a webhook channel has a secret, mcp-notify signs each request body with
HMAC-SHA256 and sends it as `X-Signature-256: sha256=<hex>`.
[`examples/webhook-receiver`](https://github.com/nirholas/mcp-notify/tree/main/examples/webhook-receiver)
is a receiver that verifies that signature and prints one line per event:

```bash
WEBHOOK_SECRET=change-me go run ./examples/webhook-receiver --addr :9000
```

Point a subscription's webhook channel at `http://<your-host>:9000/` with the same
secret. A request with a missing or wrong signature gets `401`. The example's test sends
real notifications with the daemon's own sender to prove the two agree.

## Next steps

- [Your first subscription](first-subscription.md) with the full stack
- [Webhook channel reference](../channels/webhooks.md)
- [Configuration](configuration.md)
