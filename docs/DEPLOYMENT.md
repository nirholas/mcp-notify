# Deployment Guide

This guide covers deploying MCP Notify in various environments, from local development to production Kubernetes clusters.

## Table of Contents

- [Prerequisites](#prerequisites)
- [Environment Variables](#environment-variables)
- [Railway (Recommended)](#railway-recommended)
- [Docker Compose (Development)](#docker-compose-development)
- [Docker Compose (Production)](#docker-compose-production)
- [Kubernetes with Helm](#kubernetes-with-helm)
- [Database Setup](#database-setup)
- [Monitoring Setup](#monitoring-setup)
- [Backup & Recovery](#backup-recovery)
- [Troubleshooting](#troubleshooting)

## Prerequisites

### Required
- Docker 20.10+ and Docker Compose 2.0+
- PostgreSQL 14+ (or use containerized)
- Redis 6+ (or use containerized)

### Optional
- Kubernetes 1.24+ (for K8s deployment)
- Helm 3.10+ (for Helm deployment)
- Prometheus/Grafana (for monitoring)

## Environment Variables

Every setting in the config file is also an environment variable named `MCP_WATCH_` plus the key path in capitals, with dots as underscores: `registry.poll_interval` is `MCP_WATCH_REGISTRY_POLL_INTERVAL`. A variable beats the file. The complete list is in [Configuration](getting-started/configuration.md).

### Required Variables

| Variable | Description | Example |
|----------|-------------|---------|
| `MCP_WATCH_DATABASE_URL` (or `DATABASE_URL`) | PostgreSQL connection string | `postgres://user:pass@localhost:5432/mcpwatch` |

### Optional Variables

| Variable | Description | Default |
|----------|-------------|---------|
| `MCP_WATCH_REDIS_URL` (or `REDIS_URL`) | Redis connection string. Without it the daemon runs without a cache | none |
| `MCP_WATCH_SERVER_PORT` (or `PORT`) | HTTP server port | `8080` |
| `MCP_WATCH_LOG_LEVEL` | `debug`, `info`, `warn` or `error` | `info` |
| `MCP_WATCH_REGISTRY_POLL_INTERVAL` | Registry poll interval | `5m` |
| `MCP_WATCH_TELEMETRY_METRICS_ENABLED` | Serve Prometheus metrics on their own port | `true` |
| `MCP_WATCH_TELEMETRY_METRICS_PORT` | Metrics port, which must differ from the server port | `9090` |
| `MCP_WATCH_SERVER_CORS_ORIGINS` | Allowed CORS origins, comma separated | `*` |

### Email

Email is off by default. Enabling it requires an SMTP host and a sender, and the daemon refuses to start without them.

| Variable | Description |
|----------|-------------|
| `MCP_WATCH_NOTIFICATIONS_EMAIL_ENABLED` | Set to `true` to turn email on |
| `MCP_WATCH_SMTP_HOST` | SMTP server hostname (required when email is on) |
| `MCP_WATCH_SMTP_PORT` | SMTP server port, default `587` |
| `MCP_WATCH_SMTP_USERNAME` | SMTP username |
| `MCP_WATCH_SMTP_PASSWORD` | SMTP password |
| `MCP_WATCH_SMTP_FROM` | From address, such as `alerts@example.com` or `MCP Notify <alerts@example.com>` (required when email is on) |

## Railway (Recommended)

Railway is the easiest way to deploy MCP Notify with PostgreSQL and Redis.

### One-Click Deploy

[![Deploy on Railway](https://railway.app/button.svg)](https://railway.app/template/mcp-notify)

### Manual Deployment

1. **Install Railway CLI**:
   ```bash
   npm install -g @railway/cli
   railway login
   ```

2. **Create a new project**:
   ```bash
   railway init
   ```

3. **Add PostgreSQL and Redis**:
   ```bash
   railway add --plugin postgresql
   railway add --plugin redis
   ```

4. **Deploy the app**:
   ```bash
   railway up
   ```

5. **Set environment variables** (Railway Dashboard → Variables):
   ```
   MCP_WATCH_SERVER_HOST=0.0.0.0
   MCP_WATCH_LOG_LEVEL=info
   ```

   Do not set `MCP_WATCH_SERVER_PORT` on Railway. Railway injects `PORT`, which the daemon reads, and a `MCP_WATCH_SERVER_PORT` would override it.

   Railway automatically injects `DATABASE_URL` and `REDIS_URL` from the plugins.

6. **Generate a public URL**:
   ```bash
   railway domain
   ```

### Railway Environment Variables

Railway provides these automatically when you add PostgreSQL/Redis plugins:
- `DATABASE_URL` - PostgreSQL connection string
- `REDIS_URL` - Redis connection string
- `PORT` - The port Railway expects your app to listen on

Configure these in the Railway dashboard:

| Variable | Description |
|----------|-------------|
| `MCP_WATCH_SERVER_HOST` | Set to `0.0.0.0` |
| `MCP_WATCH_SERVER_PORT` | Leave unset so the injected `PORT` is used |
| `MCP_WATCH_REGISTRY_URL` | MCP Registry URL (default: official registry) |
| `MCP_WATCH_REGISTRY_POLL_INTERVAL` | Poll interval (e.g., `5m`) |

## Docker Compose (Development)

### Quick Start

```bash
# Clone the repository
git clone https://github.com/nirholas/mcp-notify.git
cd mcp-notify

# Copy environment file
cp .env.example .env
# Edit .env with your settings

# Start all services
docker compose up -d

# Check logs
docker compose logs -f

# Access the dashboard
open http://localhost:8080
```

### docker-compose.yaml (Development)

```yaml
version: "3.8"

services:
  app:
    build: .
    ports:
      - "8080:8080"
    environment:
      - MCP_WATCH_DATABASE_URL=postgres://mcpwatch:mcpwatch@postgres:5432/mcpwatch?sslmode=disable
      - MCP_WATCH_REDIS_URL=redis://redis:6379/0
      - MCP_WATCH_LOG_LEVEL=debug
    depends_on:
      postgres:
        condition: service_healthy
      redis:
        condition: service_started
    volumes:
      - ./config.yaml:/app/config.yaml:ro

  postgres:
    image: postgres:15-alpine
    environment:
      POSTGRES_DB: mcpwatch
      POSTGRES_USER: mcpwatch
      POSTGRES_PASSWORD: mcpwatch
    volumes:
      - postgres_data:/var/lib/postgresql/data
    ports:
      - "5432:5432"
    healthcheck:
      test: ["CMD-SHELL", "pg_isready -U mcpwatch"]
      interval: 5s
      timeout: 5s
      retries: 5

  redis:
    image: redis:7-alpine
    ports:
      - "6379:6379"
    volumes:
      - redis_data:/data

  dashboard:
    build:
      context: ./web/dashboard
      dockerfile: Dockerfile
    ports:
      - "3000:80"
    depends_on:
      - app

volumes:
  postgres_data:
  redis_data:
```

## Docker Compose (Production)

### Production Considerations

1. **Use external databases**: Don't run databases in Docker for production
2. **Enable TLS**: Use a reverse proxy (nginx, Traefik) for HTTPS
3. **Resource limits**: Set memory and CPU limits
4. **Health checks**: Ensure proper health check configuration
5. **Secrets management**: Use Docker secrets or external vault

### docker-compose.prod.yaml

```yaml
version: "3.8"

services:
  app:
    image: ghcr.io/nirholas/mcp-notify:latest
    restart: always
    ports:
      - "8080:8080"
    environment:
      - MCP_WATCH_DATABASE_URL=${DATABASE_URL}
      - MCP_WATCH_REDIS_URL=${REDIS_URL}
      - MCP_WATCH_LOG_LEVEL=info
      - MCP_WATCH_TELEMETRY_METRICS_ENABLED=true
    deploy:
      resources:
        limits:
          cpus: '2'
          memory: 1G
        reservations:
          cpus: '0.5'
          memory: 256M
    healthcheck:
      test: ["CMD", "wget", "-q", "--spider", "http://localhost:8080/health"]
      interval: 30s
      timeout: 10s
      retries: 3
      start_period: 10s

  nginx:
    image: nginx:alpine
    restart: always
    ports:
      - "80:80"
      - "443:443"
    volumes:
      - ./nginx.conf:/etc/nginx/nginx.conf:ro
      - ./certs:/etc/nginx/certs:ro
    depends_on:
      - app

  prometheus:
    image: prom/prometheus:latest
    restart: always
    volumes:
      - ./prometheus.yml:/etc/prometheus/prometheus.yml:ro
      - prometheus_data:/prometheus
    command:
      - '--config.file=/etc/prometheus/prometheus.yml'
      - '--storage.tsdb.retention.time=30d'

  grafana:
    image: grafana/grafana:latest
    restart: always
    ports:
      - "3001:3000"
    volumes:
      - grafana_data:/var/lib/grafana
      - ./grafana/provisioning:/etc/grafana/provisioning:ro
    environment:
      - GF_SECURITY_ADMIN_PASSWORD=${GRAFANA_PASSWORD}

volumes:
  prometheus_data:
  grafana_data:
```

## Kubernetes with Helm

### Prerequisites

```bash
# The chart is not published to a Helm repository. Install it from a clone of this repo:
git clone https://github.com/nirholas/mcp-notify.git
cd mcp-notify/deploy/helm
```

### Basic Installation

```bash
# Create namespace
kubectl create namespace mcp-notify

# Create secrets
kubectl create secret generic mcp-notify-secrets \
  --namespace mcp-notify \
  --from-literal=database-url="postgres://..." \
  --from-literal=redis-url="redis://..."

# Install with Helm
helm install mcp-notify ./mcp-notify \
  --namespace mcp-notify \
  --values values.yaml
```

### values.yaml Example

Replace `mcp-notify.example.com` with the hostname your deployment is served on.

```yaml
replicaCount: 2

image:
  repository: ghcr.io/nirholas/mcp-notify
  tag: latest
  pullPolicy: IfNotPresent

service:
  type: ClusterIP
  port: 8080

ingress:
  enabled: true
  className: nginx
  annotations:
    cert-manager.io/cluster-issuer: letsencrypt-prod
  hosts:
    - host: mcp-notify.example.com
      paths:
        - path: /
          pathType: Prefix
  tls:
    - secretName: mcp-notify-tls
      hosts:
        - mcp-notify.example.com

resources:
  limits:
    cpu: 1000m
    memory: 512Mi
  requests:
    cpu: 100m
    memory: 128Mi

autoscaling:
  enabled: true
  minReplicas: 2
  maxReplicas: 10
  targetCPUUtilizationPercentage: 70

postgresql:
  enabled: false  # Use external database

redis:
  enabled: true
  architecture: standalone
  auth:
    enabled: false

env:
  MCP_WATCH_LOG_LEVEL: info
  MCP_WATCH_REGISTRY_POLL_INTERVAL: 5m

existingSecret: mcp-notify-secrets
```

### External database

With the bundled PostgreSQL turned off, describe your server in values and keep the password in a secret. The chart reads it into `DATABASE_PASSWORD` and builds the URL from the other fields, so the password never lands in a ConfigMap:

```bash
kubectl create secret generic db-credentials \
  --namespace mcp-notify \
  --from-literal=database-password='s3cret'
```

```yaml
postgresql:
  enabled: false

externalDatabase:
  host: db.example.internal
  port: 5432
  database: mcpwatch
  username: mcpwatch
  sslmode: verify-full
  existingSecret: db-credentials
  existingSecretKey: database-password
```

The password sits inside the connection URL, so it must be URL-safe (percent-encode `@ : / ? # %`). The alternative, shown above with `existingSecret: mcp-notify-secrets`, is a secret that holds the whole `database-url`. Both paths are described in the [chart README](https://github.com/nirholas/mcp-notify/tree/main/deploy/helm/mcp-notify).

### Upgrade

```bash
helm upgrade mcp-notify ./mcp-notify \
  --namespace mcp-notify \
  --values values.yaml
```

## Database Setup

### PostgreSQL Initial Setup

```bash
# Connect to PostgreSQL
psql -U postgres

# Create database and user
CREATE DATABASE mcpwatch;
CREATE USER mcpwatch WITH ENCRYPTED PASSWORD 'your-password';
GRANT ALL PRIVILEGES ON DATABASE mcpwatch TO mcpwatch;
```

### Run Migrations

The daemon applies its migrations on every start, so this step is optional. To run them separately from a checkout:

```bash
export DATABASE_URL="postgres://mcpwatch:your-password@localhost:5432/mcpwatch?sslmode=disable"
make migrate
```

Do not apply the `.sql` files with `psql`: they carry goose `Up` and `Down` sections and goose records which ones have run.

### Connection Pooling (PgBouncer)

For production, consider using PgBouncer:

```ini
# pgbouncer.ini
[databases]
mcpwatch = host=postgres port=5432 dbname=mcpwatch

[pgbouncer]
listen_port = 6432
listen_addr = *
auth_type = md5
auth_file = /etc/pgbouncer/userlist.txt
pool_mode = transaction
max_client_conn = 1000
default_pool_size = 20
```

## Monitoring Setup

### Prometheus Configuration

```yaml
# prometheus.yml
global:
  scrape_interval: 15s

scrape_configs:
  - job_name: 'mcp-notify'
    static_configs:
      - targets: ['app:8080']
    metrics_path: /metrics
```

### Grafana Dashboards

Import the pre-built dashboards from `deploy/grafana/dashboards/`:

1. Open Grafana (http://localhost:3001)
2. Go to Dashboards → Import
3. Upload `overview.json` and `notifications.json`

### Key Metrics to Monitor

| Metric | Alert Threshold |
|--------|----------------|
| `mcp_watch_poll_errors_total` | > 3 in 15 minutes |
| `mcp_watch_notification_failures_total` | > 10% failure rate |
| `mcp_watch_api_latency_p99` | > 500ms |
| `up{job="mcp-notify"}` | == 0 |

## Backup & Recovery

### Database Backup

```bash
# Daily backup script
#!/bin/bash
DATE=$(date +%Y%m%d_%H%M%S)
BACKUP_FILE="mcpwatch_backup_${DATE}.sql.gz"

pg_dump -U mcpwatch mcpwatch | gzip > /backups/${BACKUP_FILE}

# Upload to S3
aws s3 cp /backups/${BACKUP_FILE} s3://your-bucket/backups/

# Keep only last 30 days
find /backups -mtime +30 -delete
```

### Database Restore

```bash
# Stop the application
docker compose stop app

# Restore from backup
gunzip -c mcpwatch_backup_20240115.sql.gz | psql -U mcpwatch mcpwatch

# Restart
docker compose start app
```

### Disaster Recovery

1. **RTO (Recovery Time Objective)**: 1 hour
2. **RPO (Recovery Point Objective)**: 1 hour (with hourly backups)

**Recovery Steps:**
1. Provision new infrastructure
2. Restore database from latest backup
3. Configure Redis (ephemeral, no backup needed)
4. Deploy application
5. Update DNS

## Troubleshooting

### Common Issues

#### Connection Refused to Database

```bash
# Check if PostgreSQL is running
docker compose ps postgres

# Check logs
docker compose logs postgres

# Test connection
psql -h localhost -U mcpwatch -d mcpwatch
```

#### High Memory Usage

```bash
# Check container stats
docker stats

# Increase limits if needed
docker compose down
# Edit docker-compose.yaml to increase memory limits
docker compose up -d
```

#### Notifications Not Sending

```bash
# Check notification worker logs
docker compose logs app | grep notification

# Verify channel configuration
curl http://localhost:8080/api/v1/subscriptions/{id} \
  -H "X-API-Key: your-key"
```

### Health Checks

```bash
# Check API health
curl http://localhost:8080/health

# Expected response:
{
  "status": "healthy",
  "checks": {
    "database": "ok",
    "redis": "ok",
    "registry": "ok"
  }
}
```

### Debug Mode

```bash
# Enable debug logging
MCP_WATCH_LOG_LEVEL=debug docker compose up
```

## Security Checklist

- [ ] Change default passwords
- [ ] Enable TLS/HTTPS
- [ ] Configure firewall rules
- [ ] Set up database backups
- [ ] Enable monitoring and alerting
- [ ] Review API rate limits
- [ ] Configure log retention
- [ ] Set up intrusion detection
- [ ] Regular security updates
- [ ] Audit access logs
