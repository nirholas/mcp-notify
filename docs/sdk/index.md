---
title: Go SDK
description: The Go client package for the MCP Notify REST API
icon: simple/go
---

# Go SDK

`github.com/nirholas/mcp-notify/pkg/client` is a small Go client for the [REST API](../api/index.md). It lives in this repository, uses only the standard library, and is the only SDK. There is no JavaScript or Python package.

## Installation

```bash
go get github.com/nirholas/mcp-notify/pkg/client
```

## Quick start

The address below is the default listen address of a self-hosted daemon. Replace it with your own deployment's URL.

```go
package main

import (
    "context"
    "fmt"
    "log"

    "github.com/nirholas/mcp-notify/pkg/client"
)

func main() {
    c := client.New("http://localhost:8080")

    resp, err := c.ListChanges(context.Background(), &client.ListChangesParams{Limit: 10})
    if err != nil {
        log.Fatal(err)
    }
    for _, ch := range resp.Changes {
        fmt.Printf("%s %s %s\n", ch.DetectedAt.Format("2006-01-02 15:04"), ch.ChangeType, ch.ServerName)
    }
}
```

## Pages

- [Client](client.md): constructor, options, every method and the error type
- [Types](types.md): request, response and model structs
- [Examples](examples.md): create a subscription, page through changes, handle errors

## Authentication

Create, list, `changes`, `servers` and `stats` calls need no key. Calls on one subscription (`GetSubscription`, `UpdateSubscription`, `DeleteSubscription`, `PauseSubscription`, `ResumeSubscription`, `TestSubscription`) need that subscription's key:

```go
c := client.New("http://localhost:8080", client.WithAPIKey("mcpw_<64 hex characters>"))
```

The key is sent as the `X-API-Key` header. `CreateSubscription` returns the key in `APIKey`.

## Known mismatches with the daemon

The client was written ahead of the server in a few places. Until they are fixed:

- `SearchServers` calls `/api/v1/servers/search`, which the daemon does not serve. Use `ListServers` and filter locally.
- `ListChangesParams.Server` and `Type` are sent as `server` and `type`. The daemon ignores them.
- `Stats` expects `total_servers`, `changes_today` and `changes_this_week`. The daemon returns `server_count`, `changes_last_24h` and others, so those fields stay zero. Read the raw response if you need the others.
- `ListServersResponse.TotalCount` reads `total_count`, but the daemon returns `count`, so it stays zero. Use `len(resp.Servers)`.
- `PauseSubscription` and `ResumeSubscription` decode the reply as a `Subscription`, but the daemon returns only `{"status": "paused"}` or `{"status": "active"}`. The call succeeds and the returned struct is mostly empty.
- `SubscriptionFilter` has no `Servers` or `PackageTypes` fields, so those filters cannot be set through the client.
