# MCP Notify

## Never Miss an MCP Update Again

Stay informed about changes to the Model Context Protocol registry. Get instant notifications when new servers are added, existing ones are updated, or servers are removed.

### Why MCP Watch?

The MCP ecosystem is growing rapidly. New servers, tools, and integrations are being published every day. Keeping track of changes manually is impossible.

**MCP Notify** monitors the official MCP Registry and delivers notifications through your preferred channels - Discord, Slack, email, webhooks, Telegram, or Microsoft Teams.

### Get Started in Minutes

```bash
# Install the CLI (needs Go 1.26+) and list what changed in the last 6 hours
go install github.com/nirholas/mcp-notify/cmd/mcp-notify-cli@latest
mcp-notify-cli changes --since 6h --limit 10
```

For the full stack with PostgreSQL, clone the repository and run `docker compose up -d`.

---

## Key Features

### 🔔 Multi-Channel Notifications

Receive alerts where you work:

- **Discord** - Rich embed messages in your server
- **Slack** - Block Kit formatted notifications
- **Email** - HTML and digest options
- **Webhooks** - Integrate with any system
- **Telegram** - Bot notifications to channels
- **Microsoft Teams** - Adaptive Cards

### 🎯 Smart Filtering

Don't get overwhelmed. Subscribe only to what matters:

- Filter by **namespace** (e.g., `io.github.myorg/*`)
- Filter by **keywords** in names and descriptions
- Filter by **change type** (new, updated, removed)
- Combine filters for precise targeting

### ⚡ Real-Time Detection

Changes are detected within minutes:

- Polls the registry every 5 minutes
- Compares complete snapshots
- Tracks field-level changes
- Provides full change history

### 📊 Beautiful Dashboard

Monitor everything from one place:

- View live change feed
- Manage subscriptions
- Browse registry servers
- Export change reports

### 🔒 Secure & Reliable

Built for production:

- API key authentication
- Webhook signature verification
- Rate limiting per key
- Retry with exponential backoff
- Failed deliveries retried from the database, then marked dead_letter
