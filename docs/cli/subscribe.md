---
title: subscribe
description: Create a notification subscription from the command line
---

# mcp-notify-cli subscribe

Create a subscription on the daemon. At least one channel flag is required.

```bash
mcp-notify-cli subscribe [flags]
```

This is a single command with flags. It does not take a channel type as an argument.

## Flags

| Flag | Description |
|------|-------------|
| `--name <text>` | Subscription name. Default: `cli-subscription-<YYYYMMDD-HHMMSS>` |
| `--discord-webhook <url>` | Add a Discord channel |
| `--slack-webhook <url>` | Add a Slack channel |
| `--webhook <url>` | Add a generic webhook channel (method `POST`) |
| `--email <address>` | Add an email channel |
| `--telegram <chat-id>` | Add a Telegram channel. Needs `--telegram-bot-token` |
| `--telegram-bot-token <token>` | Token of the bot (from @BotFather) that sends to the `--telegram` chat. The daemon holds no bot token of its own, so each Telegram channel stores one |
| `--teams-webhook <url>` | Add a Microsoft Teams channel |
| `--filter <list>` | Comma-separated keywords to match |
| `--namespace <pattern>` | One namespace pattern to match |
| `--save` | Save the name and ID in the local config so you can refer to the subscription by name |

If the server has not enabled a channel type, the command exits with the daemon's reason, for example `API error: 400 Bad Request - Channel type not enabled: email notifications are disabled on this server: set notifications.email.enabled ...`. Ask the operator to turn it on, or pick another channel.

You can combine channel flags to create several channels on one subscription. The CLI cannot set a webhook secret, custom headers or an email digest mode. Use the [REST API](../api/subscriptions.md) for those.

## Output

```text
Subscription created successfully!

  ID:   <uuid>
  Name: My alerts

  IMPORTANT: Save your API key! It won't be shown again.
  API Key: mcpw_<64 hex characters>
```

The key is returned once. To manage the subscription later, store it with `mcp-notify-cli config set api_key <key>`.

## Examples

```bash
# Discord, keyword filter
mcp-notify-cli subscribe --name "DeFi servers" \
  --discord-webhook "https://discord.com/api/webhooks/<id>/<token>" \
  --filter "defi,swap"

# Slack and a generic webhook for one namespace
mcp-notify-cli subscribe \
  --slack-webhook "https://hooks.slack.com/services/<path>" \
  --webhook "https://example.com/hook" \
  --namespace "io.github.anthropics/*"

# Save under a name for later
mcp-notify-cli subscribe --name ops --email you@example.com --save
```

Namespace patterns support one `*` at the start or the end. See [filters](../api/subscriptions.md#filter-matching).
