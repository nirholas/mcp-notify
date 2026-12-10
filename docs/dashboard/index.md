---
title: Dashboard
description: The React dashboard in web/dashboard, a separate app that talks to the MCP Notify API
icon: material/view-dashboard
---

# Dashboard

`web/dashboard` is a React single-page app for browsing registry changes and managing subscriptions through the daemon's REST API. It is a separate app. The API container does not serve it, and the repository publishes no pre-built image for it.

## Pages

| Route | Page | What it shows |
|-------|------|---------------|
| `/` | Dashboard | Statistics, a live change feed and a system status card |
| `/changes` | Changes | The change feed with time range, change type and server filters |
| `/subscriptions` | Subscriptions | Create, edit, pause, resume, test and delete subscriptions |
| `/servers` | Servers | Servers in the registry, with search and a shortcut to subscribe |
| `/settings` | Settings | API key, theme, webhook testing |

See [Features](features.md) for details and [Self-Hosting](self-hosting.md) to run it.

## Quick start

```bash
cd web/dashboard
npm install
npm run dev
```

Open [http://localhost:3000](http://localhost:3000). The dev server proxies `/api` to `http://localhost:8080`, so start the daemon first.

## Technology

- React 18 with TypeScript, built with Vite
- React Router, TanStack Query for data fetching
- Tailwind CSS with Radix UI components
- Recharts for charts, react-hook-form with zod for forms
