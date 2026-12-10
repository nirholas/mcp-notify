---
title: config
description: View and change the CLI configuration file
---

# mcp-notify-cli config

Read and edit the CLI config file.

```bash
mcp-notify-cli config <command>
```

## Subcommands

| Command | What it does |
|---------|--------------|
| `show` | Print the current config. The API key is masked to its last four characters |
| `set <key> <value>` | Set one value and save the file |
| `path` | Print the config file path |

## Config file

The file is `$HOME/.mcp-notify/config.yaml`, or the path given with `--config`. It is created with `0700` directory permissions when first saved. If the file does not exist, defaults are used.

```yaml
api_endpoint: http://localhost:8080
api_key: ""
default_output: table
no_color: false
registry_url: https://registry.modelcontextprotocol.io
default_watch_interval: 1m
subscriptions: {}
```

## Keys for `config set`

| Key | Aliases | Meaning |
|-----|---------|---------|
| `api_endpoint` | `api-endpoint`, `endpoint` | Base URL of your MCP Notify daemon |
| `api_key` | `api-key`, `key` | Subscription API key sent as `X-API-Key` |
| `registry_url` | `registry-url`, `registry` | Registry the CLI reads directly |
| `default_output` | `default-output`, `output` | `table`, `json` or `yaml` (see the note in the [overview](index.md#known-limitations)) |
| `no_color` | `no-color` | `true` or `1` disables color |
| `watch_interval` | `watch-interval`, `interval` | Stored in the config file, but `watch` does not read it (use `--interval`) |

Any other key fails with `unknown config key`.

## Examples

```bash
mcp-notify-cli config set endpoint https://notify.example.com
mcp-notify-cli config set key mcpw_<64 hex characters>
mcp-notify-cli config show
mcp-notify-cli config path
```
