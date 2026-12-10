# Servers API

Read MCP servers from the official MCP Registry through your MCP Notify instance. Requests are answered by querying the registry configured in `registry.url`, so no database data is involved except for change history.

All examples use `http://localhost:8080`, the default listen address. Replace it with the URL of your own deployment. These endpoints need no API key.

## List Servers

```http
GET /api/v1/servers
```

Without parameters it pages through the whole registry and returns every server.

| Parameter | Type | Default | Description |
|-----------|------|---------|-------------|
| `search` | string | none | Only servers whose name contains this text. The registry does the matching (case insensitive, names only, not descriptions) |
| `limit` | integer | none | Most servers to return, capped at 500. A search with no `limit` returns at most 100 matches |

```bash
curl "http://localhost:8080/api/v1/servers?search=weather&limit=20"
```

`count` in the response is the number of servers in that response.

### Response

```json
{
  "servers": [
    {
      "name": "io.github.user/my-mcp-server",
      "description": "A useful MCP server",
      "repository": {
        "url": "https://github.com/user/my-mcp-server",
        "source": "github"
      },
      "version_detail": {
        "version": "1.0.0",
        "is_latest": true
      },
      "packages": [
        {
          "registry_type": "npm",
          "name": "@user/my-mcp-server",
          "version": "1.0.0"
        }
      ],
      "remotes": [
        {
          "transport_type": "streamable-http",
          "url": "https://example.com/mcp"
        }
      ],
      "created_at": "2026-01-01T00:00:00Z",
      "updated_at": "2026-01-15T12:00:00Z"
    }
  ],
  "count": 1
}
```

`packages` and `remotes` are omitted when a server has none. The [MCP server](../mcp-server/tools.md) offers the same search as its `search_servers` tool.

---

## Get Server

```http
GET /api/v1/servers/{name}
```

### Path Parameters

| Parameter | Type | Description |
|-----------|------|-------------|
| `name` | string | Server name. It contains a slash, so percent-encode it (`io.github.user%2Fmy-mcp-server`) |

### Example

```bash
curl "http://localhost:8080/api/v1/servers/io.github.user%2Fmy-mcp-server"
```

### Response

Returns the latest version of the server as one object with the fields shown above. Status 404 with `{"error": "Server not found"}` when the registry does not know the name.

---

## Server Change History

```http
GET /api/v1/servers/{name}/changes
```

Returns changes MCP Notify detected for one server, newest first, as a JSON array of [change objects](changes.md).

| Parameter | Type | Default | Description |
|-----------|------|---------|-------------|
| `limit` | integer | 50 | Maximum results (1-100) |

```bash
curl "http://localhost:8080/api/v1/servers/io.github.user%2Fmy-mcp-server/changes?limit=10"
```

The array is empty until the poller has recorded a change for that server.
