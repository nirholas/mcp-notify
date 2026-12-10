---
title: API Reference
description: Complete REST API documentation for MCP Notify
icon: material/api
---

# API Reference

The MCP Notify API is a RESTful API for managing subscriptions, querying changes, and interacting with the registry monitoring service.

## Base URL

MCP Notify is self-hosted. The daemon listens on port 8080 by default, so the examples in this section use:

```
http://localhost:8080/api/v1
```

Replace `http://localhost:8080` with the URL of your own deployment.

## Authentication

Creating a subscription and reading changes, servers, feeds and stats need no credentials. Routes under `/subscriptions/{id}` need that subscription's API key, sent as `Authorization: Bearer <key>` or in the `X-API-Key` header:

```bash
curl -H "X-API-Key: mcpw_xxxxxxxxxxxx" http://localhost:8080/api/v1/subscriptions/$SUBSCRIPTION_ID
```

!!! note "API Keys"
    A subscription's API key is returned once, in the response that creates it. Save it securely, it cannot be retrieved again. See [Authentication](authentication.md).

## Endpoints Overview

### Health & Status

These two live at the server root, not under `/api/v1`.

| Method | Endpoint | Description |
|--------|----------|-------------|
| <span class="api-method get">GET</span> | `/health` | Health check |
| <span class="api-method get">GET</span> | `/ready` | Readiness check |

### Subscriptions

| Method | Endpoint | Description |
|--------|----------|-------------|
| <span class="api-method get">GET</span> | `/subscriptions` | [List subscriptions](subscriptions.md#list-subscriptions) |
| <span class="api-method post">POST</span> | `/subscriptions` | [Create subscription](subscriptions.md#create-subscription) |
| <span class="api-method get">GET</span> | `/subscriptions/{id}` | [Get subscription](subscriptions.md#get-subscription) |
| <span class="api-method put">PUT</span> | `/subscriptions/{id}` | [Update subscription](subscriptions.md#update-subscription) |
| <span class="api-method delete">DELETE</span> | `/subscriptions/{id}` | [Delete subscription](subscriptions.md#delete-subscription) |
| <span class="api-method post">POST</span> | `/subscriptions/{id}/pause` | [Pause subscription](subscriptions.md#pause-subscription) |
| <span class="api-method post">POST</span> | `/subscriptions/{id}/resume` | [Resume subscription](subscriptions.md#resume-subscription) |
| <span class="api-method post">POST</span> | `/subscriptions/{id}/test` | [Test subscription](subscriptions.md#test-subscription) |
| <span class="api-method get">GET</span> | `/subscriptions/{id}/notifications` | Delivery records for a subscription |

### Changes

| Method | Endpoint | Description |
|--------|----------|-------------|
| <span class="api-method get">GET</span> | `/changes` | [List changes](changes.md#list-changes) |
| <span class="api-method get">GET</span> | `/changes/{id}` | [Get change details](changes.md#get-change) |

### Servers

| Method | Endpoint | Description |
|--------|----------|-------------|
| <span class="api-method get">GET</span> | `/servers` | [List servers](servers.md#list-servers) |
| <span class="api-method get">GET</span> | `/servers/{name}` | [Get server](servers.md#get-server) |
| <span class="api-method get">GET</span> | `/servers/{name}/changes` | [Server change history](servers.md#server-change-history) |

### Feeds

| Method | Endpoint | Description |
|--------|----------|-------------|
| <span class="api-method get">GET</span> | `/feeds/rss` | [RSS feed](feeds.md) |
| <span class="api-method get">GET</span> | `/feeds/atom` | [Atom feed](feeds.md) |
| <span class="api-method get">GET</span> | `/feeds/json` | [JSON feed](feeds.md) |

### Statistics

| Method | Endpoint | Description |
|--------|----------|-------------|
| <span class="api-method get">GET</span> | `/stats` | [Get statistics](statistics.md) |

### Webhook testing

| Method | Endpoint | Description |
|--------|----------|-------------|
| <span class="api-method post">POST</span> | `/webhooks/test` | [Send a test request to a webhook URL](webhooks.md#testing-webhooks) |

## Rate Limiting

The server applies one global limit of 100 requests per minute per client IP. Requests over the limit receive `429 Too Many Requests`.

## Error Responses

Errors are JSON. Handler errors use:

```json
{
  "error": "Validation failed",
  "details": {"info": "Key: 'CreateSubscriptionRequest.Name' Error:Field validation for 'Name' failed on the 'required' tag"}
}
```

See [Errors](errors.md) for status codes and the authentication error bodies.

## SDKs

- [Go SDK](../sdk/index.md): the client in `pkg/client`
- The OpenAPI spec is served by the daemon at `/api/openapi.yaml`, with Swagger UI at `/api/docs`
