# Self-Hosting Guide

Deploy your own MCP Notify instance for full control.

## Prerequisites

- **Docker** and **Docker Compose** (recommended)
- Or: Go 1.26+, PostgreSQL 15+, Redis 7+
- A server or cloud instance

---

## Quick Start with Docker Compose

### 1. Clone Repository

```bash
git clone https://github.com/nirholas/mcp-notify.git
cd mcp-notify
```

### 2. Configure Environment

```bash
cp .env.example .env
```

Edit `.env`:

```bash
# Required
MCP_WATCH_DATABASE_URL=postgres://postgres:password@db:5432/mcpwatch?sslmode=disable
MCP_WATCH_REDIS_URL=redis://redis:6379

# Optional - for email notifications. Email is off until you enable it, and
# the daemon refuses to start with it enabled but no host or sender.
MCP_WATCH_NOTIFICATIONS_EMAIL_ENABLED=true
MCP_WATCH_SMTP_HOST=smtp.gmail.com
MCP_WATCH_SMTP_PORT=587
MCP_WATCH_SMTP_USERNAME=your-email@gmail.com
MCP_WATCH_SMTP_PASSWORD=your-app-password
MCP_WATCH_SMTP_FROM=alerts@yourdomain.com
```

The daemon reads no server-wide API secret. API keys are issued per subscription when it is created.

### 3. Start Services

```bash
docker-compose up -d
```

### 4. Verify

```bash
curl http://localhost:8080/health
```

---

## Manual Installation

### Install Dependencies

```bash
# PostgreSQL
sudo apt install postgresql-15

# Redis
sudo apt install redis-server

```

Install the Go version named on the `go` line of `go.mod` from [go.dev/dl](https://go.dev/dl/).

### Build from Source

```bash
git clone https://github.com/nirholas/mcp-notify.git
cd mcp-notify
go build -o mcp-notify ./cmd/mcp-notify
go build -o mcp-notify-cli ./cmd/mcp-notify-cli
```

### Configure

```bash
cp config.example.yaml config.yaml
# Edit config.yaml with your settings
```

### Run

```bash
./mcp-notify
```

---

## Configuration Reference

### config.yaml

The daemon reads `config.yaml` from the working directory, `/app/`, `/etc/mcp-notify/` or `~/.mcp-notify/`. Every key is also an environment variable, and a variable beats the file. The file does not expand `${VAR}` references, so leave secrets such as the database URL and SMTP password out of it and supply them with `MCP_WATCH_DATABASE_URL` and `MCP_WATCH_SMTP_PASSWORD`.

```yaml
server:
  host: "0.0.0.0"
  port: 8080

registry:
  url: "https://registry.modelcontextprotocol.io"
  poll_interval: 5m
  timeout: 30s

database:
  max_connections: 25

redis:
  pool_size: 10

notifications:
  discord:
    enabled: true
    rate_limit: "30/min"
    retry_attempts: 3

  slack:
    enabled: true
    rate_limit: "30/min"

  email:
    enabled: true
    smtp:
      host: "smtp.example.com"
      port: 587
      username: "alerts@example.com"
      from: "MCP Notify <alerts@example.com>"
      tls: true

  webhook:
    enabled: true
    timeout: 10s
    retry_attempts: 5

telemetry:
  metrics:
    enabled: true
    port: 9090
```

Email is off by default. With `email.enabled: true` the daemon will not start unless `smtp.host` and `smtp.from` are set. The full key and variable reference is in [Configuration](../getting-started/configuration.md).

---

## Production Deployment

### Kubernetes

See [deploy/helm](https://github.com/nirholas/mcp-notify/tree/main/deploy/helm) for Helm chart. Put the connection strings in a secret and point the chart at it:

```bash
kubectl create secret generic mcp-notify-secrets \
  --from-literal=database-url="postgres://..." \
  --from-literal=redis-url="redis://..."

helm install mcp-notify ./deploy/helm/mcp-notify \
  --set existingSecret=mcp-notify-secrets
```

### Systemd Service

```ini
# /etc/systemd/system/mcp-notify.service
[Unit]
Description=MCP Notify
After=network.target postgresql.service redis.service

[Service]
Type=simple
User=mcp-notify
WorkingDirectory=/opt/mcp-notify
ExecStart=/opt/mcp-notify/mcp-notify
Restart=always
RestartSec=5
Environment=MCP_WATCH_DATABASE_URL=postgres://...
Environment=MCP_WATCH_REDIS_URL=redis://...

[Install]
WantedBy=multi-user.target
```

```bash
sudo systemctl enable mcp-notify
sudo systemctl start mcp-notify
```

---

## Database Setup

### PostgreSQL

```sql
CREATE DATABASE mcpwatch;
CREATE USER mcpwatch WITH PASSWORD 'your-password';
GRANT ALL PRIVILEGES ON DATABASE mcpwatch TO mcpwatch;
```

On every start the daemon applies the goose migration files embedded in the binary, so there is no separate migration step. A database created by an older version is upgraded in place. To apply them yourself, for example from a deploy job, run `make migrate` with `DATABASE_URL` set. See [database](../architecture/database.md).

### Redis

Default configuration works. For production:

```bash
# /etc/redis/redis.conf
maxmemory 256mb
maxmemory-policy allkeys-lru
```

---

## Reverse Proxy (nginx)

```nginx
server {
    listen 443 ssl http2;
    server_name watch.yourdomain.com;

    ssl_certificate /etc/letsencrypt/live/watch.yourdomain.com/fullchain.pem;
    ssl_certificate_key /etc/letsencrypt/live/watch.yourdomain.com/privkey.pem;

    location / {
        proxy_pass http://localhost:8080;
        proxy_http_version 1.1;
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
    }
}
```

---

## Monitoring

### Prometheus Metrics

Metrics available at `:9090/metrics`:

```yaml
# prometheus.yml
scrape_configs:
  - job_name: 'mcp-notify'
    static_configs:
      - targets: ['localhost:9090']
```

### Key Metrics

| Metric | Description |
|--------|-------------|
| `mcp_watch_changes_detected_total` | Total changes detected |
| `mcp_watch_notifications_sent_total` | Notifications sent by channel |
| `mcp_watch_poll_duration_seconds` | Registry poll duration |
| `mcp_watch_active_subscriptions` | Current active subscriptions |

### Health Checks

```bash
# Liveness
curl http://localhost:8080/health

# Readiness
curl http://localhost:8080/ready
```

---

## Scaling

### Horizontal Scaling

Run multiple instances behind a load balancer:

```yaml
# docker-compose.scale.yml
services:
  mcp-notify:
    deploy:
      replicas: 3
```

Replicas are safe. Every instance serves the HTTP API, and the instances share one PostgreSQL database. Only one of them, the leader, polls the registry, sends the digest emails and retries failed notifications, so a change is announced once however many replicas run. The leader is whichever instance holds a PostgreSQL advisory lock on a dedicated database connection. If it stops, crashes or loses its connection, another instance takes over within a few seconds and continues from the last stored snapshot. There is nothing to configure.

Things to know when you run more than one:

- Each instance opens one extra connection to PostgreSQL for the election, on top of the pool. Connect to PostgreSQL directly: a pooler in transaction mode (PgBouncer, for example) does not keep a session-level lock on one connection.
- Adding replicas adds API capacity and availability. It does not make polling faster: one instance does the polling.
- The log line `Leader election: this replica is the leader` shows which instance leads.
- Redis is not used for the election.

---

## Backup & Recovery

### Database Backup

```bash
pg_dump -h localhost -U mcpwatch mcpwatch > backup.sql
```

### Restore

```bash
psql -h localhost -U mcpwatch mcpwatch < backup.sql
```

---

## Troubleshooting

### Check Logs

```bash
docker-compose logs -f mcp-notify
# Or
journalctl -u mcp-notify -f
```

### Database Connection Issues

```bash
psql $MCP_WATCH_DATABASE_URL -c "SELECT 1"
```

### Redis Connection Issues

```bash
redis-cli -u $MCP_WATCH_REDIS_URL PING
```

### Enable Debug Logging

```yaml
# config.yaml
log_level: debug
```

---

## Next Steps

- [Deployment Guide](../DEPLOYMENT.md)
- [Monitoring Setup](../DEPLOYMENT.md#monitoring-setup)
- [API Documentation](../api/index.md)
