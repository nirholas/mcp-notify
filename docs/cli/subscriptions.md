---
title: subscriptions
description: List, inspect, pause, resume and delete subscriptions
---

# mcp-notify-cli subscriptions

Manage subscriptions on the daemon.

```bash
mcp-notify-cli subscriptions <command>
```

Wherever a command takes `[subscription-id]`, you can pass a name you saved with `subscribe --save`.

## Subcommands

| Command | What it does |
|---------|--------------|
| `list` | List subscriptions (`GET /api/v1/subscriptions`) |
| `show <subscription-id>` | Show one subscription (`GET /api/v1/subscriptions/{id}`) |
| `pause <subscription-id>` | Pause a subscription |
| `resume <subscription-id>` | Resume a paused subscription |
| `delete <subscription-id>` | Delete a subscription. Asks `[y/N]` unless you pass `-y` |
| `logs <subscription-id>` | Show recent notification attempts and their errors |

`delete` has one flag: `-y`, `--yes` skips the confirmation prompt. A successful delete also removes the name from the local config.

## Authentication

`show`, `pause`, `resume`, `delete` and `logs` need the subscription's own API key. Set it first:

```bash
mcp-notify-cli config set api_key mcpw_<64 hex characters>
```

`list` needs the key too. The daemon returns only the subscription that the key belongs to, so the list holds one entry. Without a key it fails with `401`.

## Examples

```bash
mcp-notify-cli subscriptions list
mcp-notify-cli subscriptions show 3f2a9c10-...
mcp-notify-cli subscriptions delete ops -y
```

## Known issues

- `pause` and `resume` currently send `PATCH /api/v1/subscriptions/{id}/status`, which the daemon does not serve. Call `POST /api/v1/subscriptions/{id}/pause` or `/resume` instead (see the [API](../api/subscriptions.md)).
- `logs` currently requests `/api/v1/subscriptions/{id}/logs`. The daemon serves `GET /api/v1/subscriptions/{id}/notifications`.
