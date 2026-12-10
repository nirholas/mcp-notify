# Changes API

Query changes the poller detected in the MCP Registry.

All examples use `http://localhost:8080`, the default listen address. Replace it with the URL of your own deployment. These endpoints need no API key.

## List Changes

```http
GET /api/v1/changes
```

### Query Parameters

| Parameter | Type | Default | Description |
|-----------|------|---------|-------------|
| `since` | string | 24 hours ago, or no limit when `server` is set | RFC 3339 timestamp (`2026-01-01T00:00:00Z`). Only changes detected after it. A malformed value returns 400 |
| `server` | string | none | Exact server name. Only that server's changes |
| `type` | string | none | `new`, `updated` or `removed`. Any other value returns 400 |
| `namespace` | string | none | Only servers in this namespace. A plain value (`io.github.acme`) matches every `io.github.acme/...` server and the one named exactly that. A value with `*` is a glob over the whole name (`io.github.*`, `*-mcp`). It is not a prefix match |
| `keywords` | string | none | Comma-separated. A change is kept if its server name or description contains any keyword, ignoring case |
| `limit` | integer | 100 | Maximum results (1-500). Values outside the range become 100 |

Changes come back newest first. There is no offset or cursor: page by moving `since` forward. The `server`, `type`, `namespace` and `keywords` filters run on the server and combine with `since` and `limit`. The `limit` applies after the filters. A per-server history is also available at [`/servers/{name}/changes`](servers.md#server-change-history).

### Response

```json
{
  "changes": [
    {
      "id": "6f1d3f0e-8c1a-4b53-9a43-0a6d2f3a9b11",
      "snapshot_id": "0c9e5b0a-3f57-4a3a-8d0e-5b2c1d7e4f10",
      "server_name": "io.github.user/my-mcp-server",
      "change_type": "updated",
      "previous_version": "1.2.0",
      "new_version": "1.3.0",
      "field_changes": [
        {
          "field": "version",
          "old_value": "1.2.0",
          "new_value": "1.3.0"
        },
        {
          "field": "description",
          "old_value": "My MCP integration",
          "new_value": "My MCP integration with vision support"
        }
      ],
      "server": {
        "name": "io.github.user/my-mcp-server",
        "description": "My MCP integration with vision support",
        "repository": {
          "url": "https://github.com/user/my-mcp-server",
          "source": "github"
        },
        "version_detail": {
          "version": "1.3.0",
          "is_latest": true
        },
        "packages": [
          {
            "registry_type": "npm",
            "name": "@user/my-mcp-server",
            "version": "1.3.0"
          }
        ],
        "created_at": "2026-01-01T00:00:00Z",
        "updated_at": "2026-01-05T10:30:00Z"
      },
      "detected_at": "2026-01-05T10:30:00Z"
    }
  ],
  "total_count": 1
}
```

`total_count` is the number of changes in this response. `previous_server` (the prior snapshot of the server) is included for updates and removals when available.

---

## Get Change

```http
GET /api/v1/changes/{id}
```

### Path Parameters

| Parameter | Type | Description |
|-----------|------|-------------|
| `id` | string | Change UUID |

Returns one change object. Status 400 for an id that is not a UUID, 404 `{"error": "Change not found"}` when it does not exist.

---

## Change Types

| Type | Description |
|------|-------------|
| `new` | Server added to registry |
| `updated` | Server metadata or version changed |
| `removed` | Server removed from registry |

---

## Field Changes

For `updated` changes, `field_changes` lists what differed between snapshots. The field names the diff engine emits are:

| Field | Description |
|-------|-------------|
| `version` | Server version |
| `description` | Server description |
| `repository` | Repository details |
| `packages` | Package entries |
| `remotes` | Remote endpoints |

---

## Examples

### Changes from a Given Date

```bash
curl "http://localhost:8080/api/v1/changes?since=2026-01-01T00:00:00Z&limit=200"
```

### Only New Servers, Filtered with jq

```bash
curl -s "http://localhost:8080/api/v1/changes?since=2026-01-01T00:00:00Z" \
  | jq '.changes[] | select(.change_type == "new") | .server_name'
```
