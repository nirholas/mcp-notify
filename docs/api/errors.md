---
title: Errors
description: Error status codes and bodies returned by the MCP Notify API
---

# Errors

## Handler errors

Errors raised by the API handlers are JSON:

```json
{
  "error": "Validation failed",
  "details": {
    "info": "Key: 'CreateSubscriptionRequest.Name' Error:Field validation for 'Name' failed on the 'required' tag"
  }
}
```

`details` is present only when there is extra information. The `code` field in the response type is not currently set.

## Authentication errors

Failures on `/subscriptions/{id}` routes return a short JSON string, for example `{"error": "invalid API key"}`. See [Authentication](authentication.md).

## Status codes

| Status | When |
|--------|------|
| 400 | Malformed JSON, failed validation, bad `since` timestamp or UUID, a channel URL that points at the server's own network, or a channel type this server has not enabled (the message names the setting) |
| 401 | Missing or wrong subscription API key |
| 404 | Subscription, change or server not found |
| 429 | More than 100 requests per minute from one IP |
| 500 | Database or registry failure |
| 503 | `/health` reports degraded, or `/ready` cannot reach the database |
