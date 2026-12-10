# Quick Start Guide

Get MCP Notify running in under 5 minutes.

## Option 1: Using Docker (Self-Hosted)

### Prerequisites

- Docker and Docker Compose installed
- A PostgreSQL database (or use the included one)

### Step 1: Clone the Repository

```bash
git clone https://github.com/nirholas/mcp-notify.git
cd mcp-notify
```

### Step 2: Configure Environment

```bash
cp .env.example .env
# Edit .env with your settings
```

### Step 3: Start Services

```bash
docker-compose up -d
```

### Step 4: Verify It's Running

```bash
curl http://localhost:8080/health
```

Expected response:
```json
{"status": "healthy", "version": "1.0.0"}
```

---

## Option 2: Using the CLI

### Install

```bash
# Using Go
go install github.com/nirholas/mcp-notify/cmd/mcp-notify-cli@latest

# Or download binary from releases
curl -L https://github.com/nirholas/mcp-notify/releases/latest/download/mcp-notify-cli-linux-amd64 -o mcp-notify-cli
chmod +x mcp-notify-cli
```

### Check for Changes

```bash
# List recent changes
mcp-notify-cli changes list --limit 10

# Watch for new servers
mcp-notify-cli changes list --type new --since 24h
```

### Create a Subscription

```bash
mcp-notify-cli subscriptions create \
  --name "My Alerts" \
  --discord-webhook "https://discord.com/api/webhooks/..."
```

---

## What's Next?

- [Create Your First Subscription](./first-subscription.md) - Detailed subscription setup
- [Discord Setup](./discord-setup.md) - Get Discord notifications
- [Filter Strategies](./filter-strategies.md) - Target specific servers
- [Self-Hosting Guide](./self-hosting.md) - Production deployment
