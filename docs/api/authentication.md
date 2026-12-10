---
title: Authentication
description: How API keys work in a self-hosted MCP Notify deployment
---

# Authentication

MCP Notify has no user accounts and no sign-up. Access is controlled per subscription with an API key.

## What needs a key

| Route | Credentials |
|-------|-------------|
| `POST /api/v1/subscriptions` | None |
| `GET /api/v1/subscriptions` | An API key. Returns only that key's subscription |
| `GET`, `PUT`, `DELETE /api/v1/subscriptions/{id}` | That subscription's API key |
| `POST /api/v1/subscriptions/{id}/pause`, `/resume`, `/test` | That subscription's API key |
| `GET /api/v1/subscriptions/{id}/notifications` | That subscription's API key |
| `POST /api/v1/webhooks/test` | Any subscription's API key |
| Changes, servers, feeds, stats, `/health`, `/ready` | None |

`GET /api/v1/subscriptions` never lists other people's subscriptions: a key sees only its own. Responses show webhook URLs shortened and secrets, bot tokens and header values masked. `POST /api/v1/subscriptions` is open, so if the daemon is reachable from the internet, restrict that route at your reverse proxy.

## Getting a key

The response to `POST /api/v1/subscriptions` includes an `api_key` field (format `mcpw_` followed by 64 hex characters). It is shown once. The server stores only a SHA-256 hash, plus the last four characters as `api_key_hint`.

## Sending a key

The server checks, in order:

1. `Authorization: Bearer <key>`
2. `X-API-Key: <key>`
3. `?api_key=<key>` query parameter (supported, but it can end up in access logs)

```bash
curl http://localhost:8080/api/v1/subscriptions/$SUBSCRIPTION_ID \
  -H "Authorization: Bearer $API_KEY"
```

Replace `http://localhost:8080` with the URL of your own deployment.

## Failures

| Status | Body |
|--------|------|
| 400 | `{"error": "invalid subscription ID"}` (the id is not a UUID) |
| 401 | `{"error": "API key required"}` |
| 401 | `{"error": "invalid API key"}` |

A key only works for the subscription it was issued with. A subscription id that does not exist gets the same `401 invalid API key` answer as a wrong key, so the API does not reveal which ids exist.
