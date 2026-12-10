---
title: Email Notifications
description: Set up email notifications with digest support
icon: material/email
tags:
  - channels
  - email
---

# Email Notifications

Receive email notifications with support for immediate alerts or digest summaries.

## Quick Setup

=== "CLI"

    ```bash
    mcp-notify-cli subscribe \
      --email "you@example.com" \
      --name "MCP Alerts"
    ```

    The CLI cannot set a digest mode. Use the API tab for that.

=== "API"

    ```bash
    curl -X POST http://localhost:8080/api/v1/subscriptions \
      -H "Content-Type: application/json" \
      -d '{
        "name": "MCP Daily Digest",
        "channels": [{
          "type": "email",
          "config": {
            "email": "you@example.com",
            "digest": "daily"
          }
        }]
      }'
    ```

## Configuration Options

| Option | Type | Required | Description |
|--------|------|----------|-------------|
| `email` | string | ✅ | Recipient email address |
| `digest` | string | ❌ | Digest frequency (see below) |

### Digest Options

| Value | Description |
|-------|-------------|
| `immediate` | Send each change as it happens (default) |
| `hourly` | Batch changes every hour |
| `daily` | Daily summary at 9 AM UTC |
| `weekly` | Weekly summary on Sundays at 9 AM UTC |

An email channel with `hourly`, `daily` or `weekly` receives one email per run with every change in the window that matches the subscription's filters, and no email for a run with no matching change. It does not receive the changes one by one. Any other value is rejected with 400 when you create or update the subscription.

The windows are fixed. The hourly digest covers the last hour, the daily digest the last 24 hours and the weekly digest the last 7 days, each ending when the job runs. If the daemon is stopped when a digest falls due, that digest is not sent later. See [Notification flow](../architecture/notifications.md#digest-scheduler) for details.

## Server Configuration

Email is off by default, and while it is off the API refuses to create or update a subscription with an email channel (`400`, naming `notifications.email.enabled`). A subscription that already has an email channel keeps it, but its test result says the channel is disabled on this server and its delivery log records each skipped notification as `failed`. Turning email on again makes those channels deliver.

Turn it on and give the server an SMTP host and a sender:

```yaml
# config.yaml
notifications:
  email:
    enabled: true
    smtp:
      host: "smtp.example.com"
      port: 587
      username: "notifications@example.com"
      from: "MCP Notify <notifications@example.com>"
      tls: true
```

With `enabled: true` the daemon refuses to start unless `smtp.host` and a valid `smtp.from` are set, and it names the missing key. With email left off, a notification for an email channel fails with `no sender registered for channel type`.

### Environment Variables

Every SMTP setting can come from the environment instead of the file, and the environment wins. Keep the password out of the file:

```bash
export MCP_WATCH_NOTIFICATIONS_EMAIL_ENABLED=true
export MCP_WATCH_SMTP_HOST="smtp.example.com"
export MCP_WATCH_SMTP_PORT=587
export MCP_WATCH_SMTP_USERNAME="notifications@example.com"
export MCP_WATCH_SMTP_PASSWORD="app-password"
export MCP_WATCH_SMTP_FROM="notifications@example.com"
```

`MCP_WATCH_SMTP_*` is shorthand for `MCP_WATCH_NOTIFICATIONS_EMAIL_SMTP_*`. The config file does not expand `${VAR}`, so a placeholder in the file is sent as written.

## Email Format

### Immediate Notification

```
Subject: 🆕 New MCP Server: awesome-database-tool

A new MCP server has been added to the registry!

Server: awesome-database-tool
Version: 1.2.0
Description: A database integration for AI assistants
Repository: https://github.com/example/awesome-database-tool

---
You're receiving this because you subscribed to MCP Notify.
Unsubscribe: https://...
```

### Daily Digest

```
Subject: 📋 MCP Registry Daily Digest - Jan 5, 2026

Here's what changed in the MCP Registry today:

NEW SERVERS (3)
• awesome-database-tool (v1.2.0)
• another-new-server (v0.1.0)
• cool-integration (v2.0.0)

UPDATED SERVERS (5)
• popular-tool: v1.0.0 → v1.1.0
• another-tool: v2.3.0 → v2.4.0
...

---
MCP Notify Daily Digest
Unsubscribe: https://...
```

## Troubleshooting

??? question "Not receiving emails?"

    1. Check spam/junk folder
    2. Verify SMTP configuration
    3. Check server logs for SMTP errors
    4. Send a test: `curl -X POST http://localhost:8080/api/v1/subscriptions/<id>/test -H "X-API-Key: <key>"`. The response lists the result or error for each channel.

??? question "Gmail not working?"

    Use an App Password:
    
    1. Enable 2FA on your Google account
    2. Go to Security → App passwords
    3. Generate a password for "Mail"
    4. Use that instead of your regular password
