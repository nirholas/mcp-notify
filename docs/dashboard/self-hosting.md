---
title: Dashboard Self-Hosting
description: Build and serve the dashboard, and point it at your own MCP Notify daemon
---

# Dashboard Self-Hosting

## Requirements

- Node.js to build (the Dockerfile builds with `node:24-alpine`)
- A running MCP Notify daemon ([self-hosting guide](../guides/self-hosting.md))

## Development server

```bash
cd web/dashboard
npm install
npm run dev
```

The dev server listens on port 3000 and proxies `/api` and `/health` to `http://localhost:8080` (see `vite.config.ts`). Change the `target` there if your daemon is elsewhere.

## Production build

```bash
cd web/dashboard
npm ci
npm run build   # type-checks, then writes static files to dist/
npm test        # unit tests for the status and channel helpers
```

Serve `dist/` with any static host, with two requirements:

1. Requests to `/api/` must be proxied to your daemon, because the app calls the relative path `/api/v1`. The System Status card also reads the daemon's `/health`, so proxy that exact path too (without it the card reports the daemon as not answering).
2. Unknown paths must fall back to `index.html`, because the app uses client-side routing.

## Docker

`web/dashboard/Dockerfile` builds the app and serves it with nginx on port 80. At start-up it substitutes `API_URL` into the nginx config, which proxies `/api/` and `/health` to that address and falls back to `index.html`.

```bash
docker build -t mcp-notify-dashboard ./web/dashboard

docker run -d -p 3000:80 \
  -e API_URL=http://host.docker.internal:8080 \
  mcp-notify-dashboard
```

Replace the `API_URL` value with your own daemon's address. Inside a Docker network that is usually the daemon's service name, for example `http://mcp-notify:8080`.

| Variable | Meaning | Default |
|----------|---------|---------|
| `API_URL` | Daemon base URL that `/api/` is proxied to | none, must be set |

There is no `API_KEY` variable. Each user enters their subscription key on the Settings page.

`web/dashboard/railway.json` configures the same Dockerfile for Railway with a health check on `/`.

## Security

The dashboard has no login of its own. Anyone who can open it can see the instance-wide subscription list (see [Features](features.md#subscriptions)). Put it behind your own authentication, for example a reverse proxy with basic auth or an identity-aware proxy.
