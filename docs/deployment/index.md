---
title: Deployment Guide
description: Deploy MCP Notify to production
icon: material/rocket-launch
---

# Deployment Guide

Deploy MCP Notify to your infrastructure.

<div class="grid cards" markdown>

-   :simple-vercel:{ .lg .middle } **Vercel**

    ---

    Deploy the documentation site to Vercel

    [:octicons-arrow-right-24: Vercel Guide](vercel-docs.md)

-   :simple-railway:{ .lg .middle } **Railway**

    ---

    One-click deployment to Railway

    [:octicons-arrow-right-24: Railway Guide](railway.md)

-   :material-train-car-container:{ .lg .middle } **Docker**

    ---

    Deploy with Docker Compose or standalone containers

    [:octicons-arrow-right-24: Docker Guide](docker.md)

-   :simple-kubernetes:{ .lg .middle } **Kubernetes**

    ---

    Production Kubernetes deployment with Helm

    [:octicons-arrow-right-24: Kubernetes Guide](kubernetes.md)

</div>

## Quick Comparison

| Platform | Best For | Difficulty | Cost |
|----------|----------|------------|------|
| **Vercel** | Documentation site | ⭐ Easy | Free |
| **Railway** | API + Full stack | ⭐ Easy | Free tier |
| **Docker Compose** | Self-hosted, development | ⭐⭐ Medium | Your infra |
| **Kubernetes** | Production, scale | ⭐⭐⭐ Advanced | Variable |

## Minimum Requirements

| Component | Minimum | Recommended |
|-----------|---------|-------------|
| **CPU** | 1 core | 2 cores |
| **Memory** | 512 MB | 1 GB |
| **Storage** | 1 GB | 10 GB |
| **PostgreSQL** | 14+ | 15+ |
| **Redis** | 6+ | 7+ |

## Architecture Overview

```mermaid
graph TB
    subgraph External
        U[Users] 
        R[MCP Registry]
    end
    
    subgraph Your Infrastructure
        LB[Load Balancer]
        subgraph App Servers
            A1[MCP Watch 1]
            A2[MCP Watch 2]
        end
        PG[(PostgreSQL)]
        RD[(Redis)]
    end
    
    U --> LB
    LB --> A1 & A2
    A1 & A2 --> PG
    A1 & A2 --> RD
    A1 & A2 --> R
```

## Environment Variables

All deployment methods use these environment variables. Every other setting follows the same `MCP_WATCH_<KEY PATH>` rule, listed in the [Configuration Reference](configuration.md).

### Required

| Variable | Description |
|----------|-------------|
| `MCP_WATCH_DATABASE_URL` (or `DATABASE_URL`) | PostgreSQL connection string |

### Optional

| Variable | Default | Description |
|----------|---------|-------------|
| `MCP_WATCH_REDIS_URL` (or `REDIS_URL`) | - | Redis connection string. Without it the daemon runs without a cache |
| `MCP_WATCH_SERVER_PORT` (or `PORT`) | `8080` | HTTP server port |
| `MCP_WATCH_LOG_LEVEL` | `info` | Logging level |
| `MCP_WATCH_REGISTRY_POLL_INTERVAL` | `5m` | Registry poll interval |
| `MCP_WATCH_TELEMETRY_METRICS_ENABLED` | `true` | Serve Prometheus metrics on port 9090 |

## Health Checks

All deployments should configure health checks:

- **Liveness**: `GET /health`
- **Readiness**: `GET /ready`

```bash
# Check health
curl http://localhost:8080/health
# {"status": "healthy"}

# Check readiness
curl http://localhost:8080/ready
# {"status": "ready", "database": "ok", "redis": "ok"}
```

## Database Migrations

Migrations run automatically on startup, and a database created by an older version is upgraded in place. The daemon has no `migrate` subcommand. To apply them separately, for example from a deploy job, use the goose command line against the files in `internal/db/migrations`, over a direct (not transaction-pooled) connection:

```bash
export DATABASE_URL="postgres://user:pass@host:5432/mcp_watch?sslmode=disable"
go run github.com/pressly/goose/v3/cmd/goose@v3.21.1 -dir internal/db/migrations postgres "$DATABASE_URL" up
```

From a checkout, `make migrate` does the same.

## Security Considerations

!!! warning "Production Checklist"

    - [ ] Use strong API keys
    - [ ] Enable TLS/HTTPS
    - [ ] Restrict database access
    - [ ] Set up network policies
    - [ ] Configure rate limiting
    - [ ] Enable audit logging
    - [ ] Regular backups
