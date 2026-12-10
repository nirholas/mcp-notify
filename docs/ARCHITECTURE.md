# Architecture

The architecture documentation lives in the docs site sources, where each page is checked against the code:

- [Overview](architecture/index.md): the three binaries, the packages inside the daemon, authentication
- [System Design](architecture/system-design.md): the poll cycle, filters and the API request path
- [Database Schema](architecture/database.md): the PostgreSQL tables and how they are created
- [Notification Flow](architecture/notifications.md): senders, delivery tracking, test sends and the digest scheduler

In one paragraph: the `mcp-notify` daemon polls the MCP Registry, compares each snapshot with the previous one, stores the changes in PostgreSQL, and delivers the changes that match each subscription's filter to Discord, Slack, email, webhook, Telegram and Microsoft Teams channels. The same process serves the REST API and the RSS, Atom and JSON feeds. `mcp-notify-cli` and the React dashboard are clients of that API, and `mcp-notify-mcp` is a standalone stdio MCP server over the registry.
