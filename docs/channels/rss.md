---
title: RSS/Atom Feeds
description: Subscribe to MCP Registry changes via RSS or Atom feeds
icon: material/rss
tags:
  - channels
  - rss
---

# RSS/Atom Feeds

Subscribe to registry changes using any feed reader.

## Available Feeds

| Feed | URL | Format |
|------|-----|--------|
| All Changes | `/api/v1/feeds/rss` | RSS 2.0 |
| All Changes | `/api/v1/feeds/atom` | Atom 1.0 |
| All Changes | `/api/v1/feeds/json` | JSON Feed |

## Feed URLs

```
# RSS
http://localhost:8080/api/v1/feeds/rss

# Atom
http://localhost:8080/api/v1/feeds/atom

# JSON Feed
http://localhost:8080/api/v1/feeds/json
```

## Configuration

The feeds list changes from the last 7 days, newest first. They take no query parameters. Set the item count, title, description and channel link in `config.yaml`:

```yaml
notifications:
  rss:
    enabled: true
    items_per_feed: 100
    title: "MCP Registry Changes"
    description: "Recent changes in the MCP Registry"
    base_url: "https://notify.example.com"
```

With `enabled: false` the three feed routes return `404`. To receive only some changes, create a [subscription](../api/subscriptions.md) with filters, or read `GET /api/v1/changes?type=new` from the [Changes API](../api/changes.md).

## Feed Readers

Popular RSS readers that work great with MCP Notify:

### Desktop

- [NetNewsWire](https://netnewswire.com/) (macOS, iOS)
- [Thunderbird](https://www.thunderbird.net/) (Cross-platform)
- [Fluent Reader](https://hyliu.me/fluent-reader/) (Cross-platform)

### Web

- [Feedly](https://feedly.com/)
- [Inoreader](https://www.inoreader.com/)
- [Feedbin](https://feedbin.com/)

### Self-Hosted

- [FreshRSS](https://freshrss.org/)
- [Miniflux](https://miniflux.app/)
- [Tiny Tiny RSS](https://tt-rss.org/)

## RSS Format Example

```xml
<?xml version="1.0" encoding="UTF-8"?>
<rss version="2.0">
  <channel>
    <title>MCP Registry Changes</title>
    <link>https://registry.modelcontextprotocol.io</link>
    <description>Recent changes in the MCP Registry</description>
    <lastBuildDate>Sun, 05 Jan 2026 10:30:00 GMT</lastBuildDate>
    
    <item>
      <title>New: io.github.example/awesome-database-tool</title>
      <link>https://registry.modelcontextprotocol.io/v0/servers/io.github.example%2Fawesome-database-tool/versions/latest</link>
      <description>New MCP server added to the registry</description>
      <pubDate>Sun, 05 Jan 2026 10:30:00 GMT</pubDate>
      <guid>6f1d3f0e-8c1a-4b53-9a43-0a6d2f3a9b11</guid>
    </item>
  </channel>
</rss>
```

## JSON Feed Example

```json
{
  "version": "https://jsonfeed.org/version/1.1",
  "title": "MCP Registry Changes",
  "home_page_url": "https://registry.modelcontextprotocol.io",
  "feed_url": "http://localhost:8080/api/v1/feeds/json",
  "items": [
    {
      "id": "6f1d3f0e-8c1a-4b53-9a43-0a6d2f3a9b11",
      "title": "New: io.github.example/awesome-database-tool",
      "url": "https://registry.modelcontextprotocol.io/v0/servers/io.github.example%2Fawesome-database-tool/versions/latest",
      "content_text": "New MCP server added to the registry",
      "date_published": "2026-01-05T10:30:00Z"
    }
  ]
}
```

## Advantages of RSS

- **No server required** - Works with the API directly
- **Privacy** - No webhook URLs to expose
- **Aggregation** - Combine with other feeds
- **Offline** - Many readers cache content
- **Universal** - Works with any RSS reader
