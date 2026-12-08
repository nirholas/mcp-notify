---
title: MCP Server Setup
description: Set up and configure the MCP Notify MCP server
icon: material/cog
---

# MCP Server Setup

The MCP server component allows AI assistants to query the MCP Registry directly.

## Installation

### From Source

```bash
go install github.com/nirholas/mcp-notify/cmd/mcp-notify-mcp@latest
```

### From Binary

Download from [GitHub Releases](https://github.com/nirholas/mcp-notify/releases).

## Running Standalone

The MCP server uses stdio transport. Send it a JSON-RPC session to check it works. The
server exits when stdin closes, so keep the pipe open for a moment while it answers:

```bash
( printf '%s\n' \
  '{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-03-26","capabilities":{},"clientInfo":{"name":"smoke","version":"0"}}}' \
  '{"jsonrpc":"2.0","method":"notifications/initialized"}' \
  '{"jsonrpc":"2.0","id":2,"method":"tools/list"}'
  sleep 2 ) | mcp-notify-mcp
```

The second response lists `search_servers`, `get_server`, `list_servers` and `get_stats`.

## Configuration

| Variable | Description | Default |
|----------|-------------|---------|
| `MCP_WATCH_REGISTRY_URL` | MCP Registry base URL | `https://registry.modelcontextprotocol.io` |

The server also reads the `registry` block of a `config.yaml` in the current directory,
`/etc/mcp-notify/` or `$HOME/.mcp-notify/` when one exists. No database is needed.

## Integration Options

### Claude Desktop

See [Claude Desktop Setup](claude-desktop.md) for detailed instructions.

```json
{
  "mcpServers": {
    "mcp-notify": {
      "command": "mcp-notify-mcp"
    }
  }
}
```

### Other MCP Clients

The server implements the standard MCP protocol over stdio. It can be used with any MCP-compatible client.

### With Arguments

Pass a custom registry URL:

```json
{
  "mcpServers": {
    "mcp-notify": {
      "command": "mcp-notify-mcp",
      "env": {
        "MCP_WATCH_REGISTRY_URL": "https://custom-registry.example.com"
      }
    }
  }
}
```

## Architecture

```mermaid
graph LR
    A[AI Assistant] -->|MCP Protocol over stdio| B[mcp-notify-mcp]
    B -->|HTTPS| C[MCP Registry]
```

The MCP server receives tool calls on stdin, queries the MCP Registry for each call
(there is no cache), and writes the result to stdout. Errors from the registry come
back as MCP tool errors.
