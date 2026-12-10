# MCP Notify

MCP Notify is a set of Go tools that watch the official MCP Registry and alert you through Discord, Slack, email, Telegram, Microsoft Teams, signed webhooks or RSS when MCP servers are added, updated or removed. It ships a CLI, an MCP server for AI assistants, a REST API daemon and a Go client.

<p align="center">
  <img src="docs/assets/logo.svg" alt="MCP Notify" width="200" />
</p>

<p align="center">
  <a href="https://go.dev/">
    <img src="https://img.shields.io/badge/Go-1.26+-00ADD8?style=flat&logo=go" alt="Go Version" />
  </a>
  <a href="LICENSE">
    <img src="https://img.shields.io/badge/License-All_rights_reserved-lightgrey.svg" alt="License: all rights reserved" />
  </a>
  <a href="https://registry.modelcontextprotocol.io">
    <img src="https://img.shields.io/badge/MCP-Registry-purple" alt="MCP Registry" />
  </a>
</p>

<p align="center">
  <a href="#-features">Features</a> •
  <a href="#-quick-start">Quick Start</a> •
  <a href="#-documentation">Docs</a> •
  <a href="#-deployment">Deploy</a> •
  <a href="#-contributing">Contributing</a>
</p>

<p align="center">
  <a href="https://mcp-notify.modelcontextprotocol.name">
    <img src="https://img.shields.io/badge/MCP_Notify_Docs-blue" alt="MCP Notify Docs" />
  </a>
  <a href="./web/dashboard">
    <img src="https://img.shields.io/badge/MCP_Notify_Dashboard-purple" alt="MCP Notify Dashboard" />
  </a>
</p>

---

MCP Notify monitors the [official MCP Registry](https://registry.modelcontextprotocol.io) for changes and delivers notifications through multiple channels. Track new servers, version updates, and removals across the entire ecosystem or filter to specific namespaces and keywords.

## ✨ Features

### Core Capabilities
- **Real-time Monitoring**: Poll the MCP Registry at configurable intervals
- **Smart Diffing**: Detect new servers, updates, version changes, and removals
- **Flexible Filtering**: Subscribe to specific namespaces, keywords, or server patterns
- **Change History**: Full audit trail of all detected changes with timestamps

### Notification Channels
- **Discord**: Rich embeds with server details and direct links
- **Slack**: Interactive messages with action buttons
- **Email**: Immediate emails or hourly, daily and weekly digests
- **Webhooks**: Generic HTTP webhooks for custom integrations
- **RSS/Atom**: Subscribe via any feed reader
- **Telegram**: Bot notifications via Telegram Bot API
- **Microsoft Teams**: Adaptive Cards with full Teams integration

### Deployment Options
- **Docker Compose**: One command (`docker compose up -d`) brings up the full stack
- **Self-Hosted**: Deploy your own instance via Docker or Kubernetes
- **CLI Tool**: One-off checks and local monitoring

### Developer Experience
- **REST API**: Full API for programmatic subscription management
- **Web Dashboard**: Visual configuration and monitoring interface
- **Go SDK**: Embed in your own applications
- **OpenAPI Spec**: Generate clients in any language

## 🏗️ Architecture

```
┌────────────────────────────────────────────────────────────────┐
│                        MCP Notify                              │
├────────────────────────────────────────────────────────────────┤
│                                                                │
│  ┌──────────┐    ┌──────────┐    ┌──────────────────────────┐  │
│  │  Poller  │───▶│  Differ  │───▶│  Notification Dispatcher │  │
│  └──────────┘    └──────────┘    └──────────────────────────┘  │
│       │               │                      │                 │
│       ▼               ▼                      ▼                 │
│  ┌──────────┐    ┌──────────┐    ┌──────────────────────────┐  │
│  │ Registry │    │ Snapshot │    │        Channels          │  │
│  │   API    │    │  Store   │    │  ┌───────┐ ┌───────────┐ │  │
│  └──────────┘    └──────────┘    │  │Discord│ │   Slack   │ │  │
│                       │          │  └───────┘ └───────────┘ │  │
│                       ▼          │  ┌───────┐ ┌───────────┐ │  │
│                  ┌──────────┐    │  │ Email │ │  Webhook  │ │  │
│                  │PostgreSQL│    │  └───────┘ └───────────┘ │  │
│                  └──────────┘    │  ┌───────┐               │  │
│                                  │  │  RSS  │               │  │
│                                  │  └───────┘               │  │
│                                  └──────────────────────────┘  │
│                                                                │
│  ┌──────────────────────────────────────────────────────────┐  │
│  │                       REST API                           │  │
│  │  /subscriptions  /changes  /feeds  /health  /metrics     │  │
│  └──────────────────────────────────────────────────────────┘  │
│                                                                │
│  ┌──────────────────────────────────────────────────────────┐  │
│  │                    Web Dashboard                         │  │
│  │  React + TypeScript + Tailwind + shadcn/ui               │  │
│  └──────────────────────────────────────────────────────────┘  │
│                                                                │
└────────────────────────────────────────────────────────────────┘
```

## 🚀 Quick Start

### Try It in 30 Seconds (no database)

You need Go 1.26+. This talks straight to the official MCP Registry:

```bash
go install github.com/nirholas/mcp-notify/cmd/mcp-notify-cli@latest

# Servers published or updated in the last 6 hours
mcp-notify-cli changes --since 6h --limit 10

# Find and inspect servers
mcp-notify-cli servers search filesystem --limit 5
mcp-notify-cli servers show ac.compare/air-conditioners
```

Runnable examples live in [`examples/`](examples): [`recent-servers`](examples/recent-servers)
(`go run ./examples/recent-servers --since 3h`) and [`webhook-receiver`](examples/webhook-receiver)
(verifies the HMAC signature on mcp-notify webhooks). The step-by-step tutorial is
[Try it without a database](docs/getting-started/try-it-without-a-database.md).

### Use It From an AI Assistant (MCP server)

`mcp-notify-mcp` exposes `search_servers`, `get_server`, `list_servers` and `get_stats` over stdio:

```bash
go install github.com/nirholas/mcp-notify/cmd/mcp-notify-mcp@latest
```

```json
{ "mcpServers": { "mcp-notify": { "command": "mcp-notify-mcp" } } }
```

### Self-Hosted with Docker

```bash
# Clone the repository
git clone https://github.com/nirholas/mcp-notify.git
cd mcp-notify

# Configure environment
cp .env.example .env
# Edit .env with your settings
cp config.example.yaml config.yaml

# Build the image and start the API, PostgreSQL and Redis
docker compose up -d

# API at http://localhost:8080 (health check: /health, OpenAPI spec: /api/docs)
```

The React dashboard in [`web/dashboard`](web/dashboard) is a separate Vite app
(`cd web/dashboard && npm install && npm run dev`); it is not served by the API container.

### Create a Subscription

Once your instance is running, manage subscriptions through its REST API:

```bash
# Create a webhook subscription via API
curl -X POST http://localhost:8080/api/v1/subscriptions \
  -H "Content-Type: application/json" \
  -d '{
    "name": "My DeFi Alerts",
    "filters": {
      "keywords": ["defi", "ethereum", "swap"],
      "namespaces": ["io.github.*"]
    },
    "channels": [{
      "type": "discord",
      "config": {
        "webhook_url": "https://discord.com/api/webhooks/..."
      }
    }]
  }'
```

### Using the CLI

```bash
# Install CLI
go install github.com/nirholas/mcp-notify/cmd/mcp-notify-cli@latest

# Check for recent changes
mcp-notify-cli changes --since 24h

# Watch with live output
mcp-notify-cli watch --filter "defi,blockchain" --output json

# Subscribe to notifications
mcp-notify-cli subscribe \
  --discord-webhook "https://discord.com/api/webhooks/..." \
  --filter "io.github.myorg/*"
```

## 📦 Installation

### Prerequisites
- Go 1.26+ (for building from source)
- PostgreSQL 15+ (for persistence)
- Redis 7+ (optional, for caching)
- Docker & Docker Compose (for containerized deployment)

### From Source

```bash
git clone https://github.com/nirholas/mcp-notify.git
cd mcp-notify
make build
./bin/mcp-notify --config config.yaml
```

### Docker

No prebuilt image is published yet, so build it from the Dockerfile:

```bash
docker build -t mcp-notify .
docker run -p 8080:8080 \
  -e MCP_WATCH_DATABASE_URL="postgres://user:password@host:5432/mcp_watch?sslmode=disable" \
  mcp-notify
```

### Kubernetes

The Helm chart lives in this repository (it is not published to a chart repository):

```bash
helm install mcp-notify ./deploy/helm/mcp-notify
```

Settings are in [`deploy/helm/mcp-notify/values.yaml`](deploy/helm/mcp-notify/values.yaml); see the
[Kubernetes guide](docs/deployment/kubernetes.md).

## 🔧 Configuration

### Environment Variables

| Variable | Description | Default |
|----------|-------------|---------|
| `MCP_WATCH_REGISTRY_URL` | MCP Registry API URL | `https://registry.modelcontextprotocol.io` |
| `MCP_WATCH_REGISTRY_POLL_INTERVAL` | Polling interval (minimum `30s`) | `5m` |
| `MCP_WATCH_DATABASE_URL` | PostgreSQL connection string | Required |
| `MCP_WATCH_REDIS_URL` | Redis connection string | Optional |
| `MCP_WATCH_SERVER_PORT` | API server port | `8080` |
| `MCP_WATCH_LOG_LEVEL` | Log level (debug, info, warn, error) | `info` |
| `MCP_WATCH_NOTIFICATIONS_EMAIL_ENABLED` | Turn email on. Needs `MCP_WATCH_SMTP_HOST` and `MCP_WATCH_SMTP_FROM` | `false` |

Every key in the file is also a variable named `MCP_WATCH_` plus the key path in capitals with dots as underscores, and a variable beats the file. `DATABASE_URL`, `REDIS_URL` and `PORT` work too. The daemon takes one option, `--config <path>`. See the [Configuration Reference](docs/deployment/configuration.md) for every key, and note that the file does not expand `${VAR}`.

### Configuration File

```yaml
# config.yaml
server:
  port: 8080
  host: "0.0.0.0"
  cors:
    origins: ["*"]

registry:
  url: "https://registry.modelcontextprotocol.io"
  poll_interval: 5m
  timeout: 30s
  retry_attempts: 3

database:
  url: "postgres://user:pass@localhost:5432/mcp_watch?sslmode=disable"
  max_connections: 25
  
redis:
  url: "redis://localhost:6379/0"
  
notifications:
  discord:
    enabled: true
    rate_limit: 30/min
  slack:
    enabled: true
    rate_limit: 30/min
  email:
    enabled: false  # set to true once smtp.host and smtp.from are real
    smtp:
      host: "smtp.example.com"
      port: 587
      username: ""
      password: ""  # set MCP_WATCH_SMTP_PASSWORD instead of writing it here
      from: "mcp-notify@example.com"
  webhook:
    enabled: true
    timeout: 10s
    retry_attempts: 3
  rss:
    enabled: true
    items_per_feed: 100
    
telemetry:
  metrics:
    enabled: true
    port: 9090
  tracing:
    enabled: false
    endpoint: ""
```

## 📡 API Reference

### Subscriptions

```bash
# Create subscription
POST /api/v1/subscriptions

# List subscriptions
GET /api/v1/subscriptions

# Get subscription
GET /api/v1/subscriptions/{id}

# Update subscription
PUT /api/v1/subscriptions/{id}

# Delete subscription
DELETE /api/v1/subscriptions/{id}

# Pause/resume subscription
POST /api/v1/subscriptions/{id}/pause
POST /api/v1/subscriptions/{id}/resume
```

### Changes

```bash
# Get recent changes
GET /api/v1/changes?since=2025-01-01T00:00:00Z&limit=100

# Get change details
GET /api/v1/changes/{id}

# Get changes for specific server
GET /api/v1/changes?server=io.github.example/my-server
```

### Feeds

```bash
# RSS feed (all changes)
GET /api/v1/feeds/rss

# Atom feed (all changes)
GET /api/v1/feeds/atom

# Filtered feed
GET /api/v1/feeds/rss?namespace=io.github.*&keywords=defi
```

### Health & Metrics

```bash
# Health check
GET /health

# Readiness check
GET /ready

# Prometheus metrics
GET /metrics
```

Full API documentation available at `/api/docs` when running the server, or see [api/openapi.yaml](api/openapi.yaml).

## 🔔 Notification Formats

### Discord

Rich embeds include:
- Server name and description
- Change type (new, updated, removed)
- Version information
- Direct link to registry
- Package registry links (npm, PyPI, etc.)

### Slack

Interactive messages with:
- Expandable server details
- Quick action buttons
- Thread support for related changes

### Email Digest

Email channels can be immediate or a digest, set with `digest` in the channel config:
- `immediate` (default): one email per change
- `hourly`: one email at minute 0 with the last hour's matching changes
- `daily`: one email at 09:00 UTC with the last 24 hours
- `weekly`: one email on Sunday at 09:00 UTC with the last 7 days

A run with no matching change sends nothing. A digest that falls due while the daemon is stopped is not sent later.

### Webhook Payload

```json
{
  "event_type": "server.updated",
  "timestamp": "2025-01-04T12:00:00Z",
  "server": {
    "name": "io.github.example/my-server",
    "description": "An example MCP server",
    "version": "2.0.0",
    "previous_version": "1.5.0",
    "packages": [...],
    "remotes": [...]
  },
  "changes": [
    {
      "field": "version",
      "old_value": "1.5.0",
      "new_value": "2.0.0"
    },
    {
      "field": "description",
      "old_value": "...",
      "new_value": "..."
    }
  ],
  "registry_url": "https://registry.modelcontextprotocol.io/v0/servers/io.github.example%2Fmy-server"
}
```

## ❓ FAQ

**What is MCP Notify?**
A set of Go tools that poll the official [MCP Registry](https://registry.modelcontextprotocol.io), compare each snapshot with the last one, and report servers that were added, updated or removed. You can read the changes in a terminal, ask an AI assistant about them through an MCP server, or have the daemon push them to Discord, Slack, email, Telegram, Microsoft Teams, webhooks or RSS.

**Is it free? What does it cost?**
The repository has no pricing, paid tier or hosted service of its own. You run it yourself. The source is public, but the [LICENSE](LICENSE) file reserves all rights, so ask the owner before reusing it.

**Does it need an API key or a database?**
The CLI (`mcp-notify-cli`) and the MCP server (`mcp-notify-mcp`) need neither: they read the public registry directly. The daemon (`mcp-notify`) needs PostgreSQL 15+ and optionally Redis 7+. Discord, Slack and Telegram alerts need a webhook URL or bot token that you create in those services.

**How do I add it to Claude Desktop, Claude Code or Cursor?**
Run `go install github.com/nirholas/mcp-notify/cmd/mcp-notify-mcp@latest`, then register the stdio command `mcp-notify-mcp`. In Claude Code: `claude mcp add mcp-notify -- mcp-notify-mcp`. For Claude Desktop and Cursor use the JSON snippet in [Use It From an AI Assistant](#use-it-from-an-ai-assistant-mcp-server). The server exposes four read-only tools: `search_servers`, `get_server`, `list_servers` and `get_stats`.

**How often does it check the registry?**
The daemon polls every 5 minutes by default (`MCP_WATCH_REGISTRY_POLL_INTERVAL`, minimum 30 seconds). `mcp-notify-cli watch` polls every minute by default (`--interval`).

**Is there a package on npm or PyPI?**
No. It is a Go project: install the binaries with `go install`, or build the Docker image from the Dockerfile. There is no prebuilt container image or release archive yet.

## 📖 Documentation

| Document | Description |
|----------|-------------|
| [Architecture](docs/ARCHITECTURE.md) | System design, components, and data flow |
| [API Reference](docs/API.md) | Complete REST API documentation |
| [Deployment Guide](docs/DEPLOYMENT.md) | Docker, Kubernetes, and production setup |
| [Notification Channels](docs/NOTIFICATION_CHANNELS.md) | Channel configuration and troubleshooting |
| [Demo Guide](docs/DEMO.md) | Hands-on walkthrough and examples |
| [Contributing](CONTRIBUTING.md) | Development setup and guidelines |

## 🧪 Testing

```bash
# Run unit tests
make test

# Run integration tests (requires Docker)
make test-integration

# Run e2e tests
make test-e2e

# Run all tests with coverage
make test-coverage
```

## 🤝 Contributing

We welcome contributions! Please see [CONTRIBUTING.md](CONTRIBUTING.md) for guidelines.

### Development Setup

```bash
# Clone repo
git clone https://github.com/nirholas/mcp-notify.git
cd mcp-notify

# Install dependencies
make deps

# Start development services
make dev-services

# Run in development mode with hot reload
make dev

# Run linters
make lint

# Generate code (API clients, mocks, etc.)
make generate
```

## 📄 License

All rights reserved. The source is public for reading, but the [LICENSE](LICENSE) file grants no permission to use, copy, modify or distribute it without the owner's written permission.

## 🙏 Acknowledgments

- [Model Context Protocol](https://modelcontextprotocol.io/) team for the protocol and registry
- [MCP Registry](https://github.com/modelcontextprotocol/registry) maintainers
- All contributors to this project

## 📞 Support

- **Documentation**: [docs/](docs/)
- **Issues**: [GitHub Issues](https://github.com/nirholas/mcp-notify/issues)
- **Discussions**: [GitHub Discussions](https://github.com/nirholas/mcp-notify/discussions)
- **X (Twitter)**: [@nichxbt](https://x.com/nichxbt)

---

<p align="center">
  Made with ❤️ for the MCP community
</p>

---

**Built with ❤️ for the MCP community**

---

## 🌐 Live HTTP Deployment

**MCP Notify** is deployed and accessible over HTTP via [MCP Streamable HTTP](https://modelcontextprotocol.io/specification/2025-03-26/basic/transports#streamable-http) transport, no local installation required.

**Endpoint:**
```
https://modelcontextprotocol.name/mcp/mcp-notify
```

### Connect from any MCP Client

This hosted gateway is run by modelcontextprotocol.name and exposes a smaller two-tool surface than the four-tool stdio server in this repository. Add it to your MCP client configuration (Claude Desktop, Cursor, SperaxOS, etc.):

```json
{
  "mcpServers": {
    "mcp-notify": {
      "type": "http",
      "url": "https://modelcontextprotocol.name/mcp/mcp-notify"
    }
  }
}
```

### Available Tools (2)

| Tool | Description |
|------|-------------|
| `list_mcp_servers` | List popular MCP servers |
| `search_mcp_servers` | Search MCP servers |

### Example Requests

**List popular MCP servers:**
```bash
curl -X POST https://modelcontextprotocol.name/mcp/mcp-notify \
  -H "Content-Type: application/json" \
  -d '{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"list_mcp_servers","arguments":{}}}'
```

**Search MCP servers:**
```bash
curl -X POST https://modelcontextprotocol.name/mcp/mcp-notify \
  -H "Content-Type: application/json" \
  -d '{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"search_mcp_servers","arguments":{"query":"crypto"}}}'
```

### List All Tools

```bash
curl -X POST https://modelcontextprotocol.name/mcp/mcp-notify \
  -H "Content-Type: application/json" \
  -d '{"jsonrpc":"2.0","id":1,"method":"tools/list"}'
```

### Also Available On

- **[GitHub](https://github.com/nirholas/mcp-notify)** - Source code, releases, and issue tracker
- **All 27 MCP servers**: see the full catalog at [modelcontextprotocol.name](https://modelcontextprotocol.name)

> Powered by [modelcontextprotocol.name](https://modelcontextprotocol.name), the open MCP HTTP gateway

## Documentation

Full documentation site: **https://mcp-notify.modelcontextprotocol.name/** (MkDocs on Cloudflare Pages; build and deploy steps in [docs/contributing/docs-deployment.md](docs/contributing/docs-deployment.md)).

- [Getting started](docs/getting-started.md) covers install and first run.
- [Examples](docs/examples.md) has copy-paste snippets.

## Star History

[![Star History Chart](https://api.star-history.com/svg?repos=nirholas/mcp-notify&type=Date)](https://www.star-history.com/#nirholas/mcp-notify&Date)

<!-- three.ws:growth -->
## Support the project

If mcp-notify saves you time, **[star it on GitHub](https://github.com/nirholas/mcp-notify)**. Stars are how other developers and AI agents find the repositories worth trusting, and they cost you one click.

Know someone who would use it? [Post on X](https://twitter.com/intent/tweet?text=mcp-notify%3A%20Monitor%20the%20Model%20Context%20Protocol%20(MCP)%20Registry%20for%20new%2C%20updated%2C%20and%20removed%20servers&url=https%3A%2F%2Fgithub.com%2Fnirholas%2Fmcp-notify) · [Share on Bluesky](https://bsky.app/intent/compose?text=mcp-notify%3A%20Monitor%20the%20Model%20Context%20Protocol%20(MCP)%20Registry%20for%20new%2C%20updated%2C%20and%20removed%20servers%20https%3A%2F%2Fgithub.com%2Fnirholas%2Fmcp-notify) · [Share on LinkedIn](https://www.linkedin.com/sharing/share-offsite/?url=https%3A%2F%2Fgithub.com%2Fnirholas%2Fmcp-notify) · [Submit to Hacker News](https://news.ycombinator.com/submitlink?u=https%3A%2F%2Fgithub.com%2Fnirholas%2Fmcp-notify&t=mcp-notify%3A%20Monitor%20the%20Model%20Context%20Protocol%20(MCP)%20Registry%20for%20new%2C%20updated%2C%20and%20removed%20servers) · [Share on Reddit](https://www.reddit.com/submit?url=https%3A%2F%2Fgithub.com%2Fnirholas%2Fmcp-notify&title=mcp-notify%3A%20Monitor%20the%20Model%20Context%20Protocol%20(MCP)%20Registry%20for%20new%2C%20updated%2C%20and%20removed%20servers)

## Built for AI agents too

Coding agents and LLM tooling can read this repo directly: [AGENTS.md](./AGENTS.md), [llms.txt](./llms.txt), [llms-full.txt](./llms-full.txt). Point an agent at `https://github.com/nirholas/mcp-notify` and it has the context it needs.

## More from the same author

- [All repositories by nirholas](https://github.com/nirholas/nirholas#readme): the full catalog, grouped by topic
- [three.ws](https://three.ws): the platform for 3D AI agents with Solana wallets, a skill marketplace and x402 payments
- Questions or ideas: [open an issue](https://github.com/nirholas/mcp-notify/issues) or [start a discussion](https://github.com/nirholas/mcp-notify/discussions)

## Contributors

[![Contributors](https://contrib.rocks/image?repo=nirholas/mcp-notify)](https://github.com/nirholas/mcp-notify/graphs/contributors)

<!-- /three.ws:growth -->

<!-- nirholas:watermark -->

---

<p align="center">
  Built by <a href="https://github.com/nirholas"><b>nirholas</b></a> · <a href="https://x.com/nichxbt">@nichxbt</a> · <a href="https://github.com/nirholas">github.com/nirholas</a>
</p>

<!-- /nirholas:watermark -->
