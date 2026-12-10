# CLI Usage Guide

Task-oriented examples for `mcp-notify-cli`. Every command and flag below exists in the CLI source. For the complete reference, see the [CLI Reference](../cli/index.md).

## Installation

```bash
go install github.com/nirholas/mcp-notify/cmd/mcp-notify-cli@latest
```

Or build it from a clone of the repository:

```bash
go build -o mcp-notify-cli ./cmd/mcp-notify-cli
```

Check it works:

```bash
mcp-notify-cli version
```

---

## Configuration

The CLI reads `$HOME/.mcp-notify/config.yaml` (or the file named by `--config`). It does not read environment variables. There is no `--api-key` flag either, so the key lives in the config file.

```bash
# Point the CLI at your daemon (default http://localhost:8080)
mcp-notify-cli config set api_endpoint https://your-instance.example.com

# Store a subscription's API key (sent as X-API-Key)
mcp-notify-cli config set api_key mcpw_<64 hex characters>

# Show the config (the key is masked) and where the file lives
mcp-notify-cli config show
mcp-notify-cli config path
```

See [config](../cli/config.md) for all keys. The `api_endpoint` is the daemon's base URL without `/api/v1`.

---

## Recent changes

```bash
# Last 24 hours (the default)
mcp-notify-cli changes

# Last week, at most 100, as JSON
mcp-notify-cli changes --since 7d --limit 100 -o json

# Last two hours
mcp-notify-cli changes --since 2h
```

`--since` accepts Go durations (`90m`, `24h`) plus `d` for days and `w` for weeks. Output formats are `table` (default), `json` and `yaml`, selected with `-o` or with `default_output` in the config file. If the daemon is unreachable, `changes` falls back to the registry and says so on stderr. Details: [changes](../cli/changes.md).

## Watching the registry live

`watch` polls the registry directly and prints what changed since its last poll. It does not need a daemon.

```bash
mcp-notify-cli watch                                   # every minute
mcp-notify-cli watch --filter "defi,ethereum"          # keyword filter
mcp-notify-cli watch --namespace "io.github.*" --interval 5m
```

The shortest interval is 30 seconds. Press `Ctrl+C` to stop. Details: [watch](../cli/watch.md).

---

## Subscriptions

### Create one

`subscribe` is one command with a flag per channel type. There is no `subscriptions create`.

```bash
mcp-notify-cli subscribe --name "DeFi servers" \
  --discord-webhook "https://discord.com/api/webhooks/<id>/<token>" \
  --filter "defi,swap"
```

Other channel flags are `--slack-webhook`, `--webhook`, `--email`, `--telegram <chat-id>` and `--teams-webhook`; you can combine several. `--namespace` adds one namespace pattern and `--save` remembers the subscription by name. The API key is printed once, so store it right away:

```bash
mcp-notify-cli config set api_key mcpw_<64 hex characters>
```

The CLI cannot set a webhook secret, custom headers or an email digest mode. Use the [REST API](../api/subscriptions.md) for those.

### Manage them

```bash
mcp-notify-cli subscriptions list
mcp-notify-cli subscriptions show <subscription-id>
mcp-notify-cli subscriptions pause <subscription-id>
mcp-notify-cli subscriptions resume <subscription-id>
mcp-notify-cli subscriptions delete <subscription-id> -y      # -y skips the prompt
mcp-notify-cli subscriptions logs <subscription-id>
```

`subscriptions list` needs the API key and shows only the subscription that key belongs to. Name a subscription with `subscribe --save` and you can pass the name instead of the ID. There is no `subscriptions update`; to change filters or channels use `PUT /api/v1/subscriptions/{id}`. See [subscriptions](../cli/subscriptions.md) for the known `pause`, `resume` and `logs` limitations.

### Send a test notification

The CLI has no test command. Call the API, which sends a real test message through every channel of the subscription and reports each result:

```bash
curl -X POST https://your-instance.example.com/api/v1/subscriptions/<subscription-id>/test \
  -H "X-API-Key: mcpw_<64 hex characters>"
```

---

## Servers

```bash
mcp-notify-cli servers list --limit 10
mcp-notify-cli servers search filesystem --limit 5
mcp-notify-cli servers show io.github.example/my-server
mcp-notify-cli servers history io.github.example/my-server
```

## Comparing snapshots

```bash
mcp-notify-cli diff --help
```

`diff` compares two registry snapshots and can save one to a file. See [diff](../cli/diff.md).

---

## Scripting

With `-o json` the list commands print a bare JSON array, so `jq` paths start with `.[]`.

```bash
# Names of servers added or updated in the last 24 hours
mcp-notify-cli changes --since 24h -o json | jq -r '.[] | "\(.change_type)\t\(.server_name)"'

# Export a week of changes to CSV
mcp-notify-cli changes --since 7d --limit 500 -o json | \
  jq -r '.[] | [.detected_at, .change_type, .server_name, .new_version] | @csv' > changes.csv
```

A small loop that reports once an hour:

```bash
#!/bin/bash
while true; do
  count=$(mcp-notify-cli changes --since 1h -o json | jq length)
  echo "$(date -u +%FT%TZ) $count changes in the last hour"
  sleep 3600
done
```

---

## Tips

### Aliases

```bash
alias mcpw="mcp-notify-cli"
alias mcpw-new="mcp-notify-cli changes --since 24h"
alias mcpw-watch="mcp-notify-cli watch --interval 1m"
```

### Completion

```bash
mcp-notify-cli completion bash > /etc/bash_completion.d/mcp-notify-cli
mcp-notify-cli completion zsh > "${fpath[1]}/_mcp-notify-cli"
mcp-notify-cli completion fish > ~/.config/fish/completions/mcp-notify-cli.fish
```

---

## Troubleshooting

### "Connection refused" or "Could not connect to API"

Check which daemon the CLI is calling and that it answers:

```bash
mcp-notify-cli config show
curl -v http://localhost:8080/health
```

If the endpoint is wrong, run `mcp-notify-cli config set api_endpoint <url>`.

### 401 or "API key required"

The command needs a subscription key and none is stored, or it belongs to another subscription:

```bash
mcp-notify-cli config set api_key mcpw_<64 hex characters>
```

### Output looks wrong in a script

Pass `-o json`, or make it the default with `mcp-notify-cli config set default_output json`. An explicit `-o` always wins over the config file, and an unknown format is refused with an error instead of printing a table.
