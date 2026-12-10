---
title: Examples
description: Working examples for the Go client
---

# Examples

The address `http://localhost:8080` is the default of a self-hosted daemon. Replace it with your own deployment's URL.

## Create a subscription and keep its key

```go
package main

import (
    "context"
    "fmt"
    "log"
    "os"

    "github.com/nirholas/mcp-notify/pkg/client"
)

func main() {
    c := client.New("http://localhost:8080")
    ctx := context.Background()

    created, err := c.CreateSubscription(ctx, &client.CreateSubscriptionRequest{
        Name: "Database servers",
        Filters: client.SubscriptionFilter{
            Keywords:    []string{"database", "sql"},
            ChangeTypes: []string{"new", "updated"},
        },
        Channels: []client.Channel{{
            Type:   "discord",
            Config: map[string]interface{}{"webhook_url": os.Getenv("DISCORD_WEBHOOK")},
        }},
    })
    if err != nil {
        log.Fatal(err)
    }

    // The key is returned only once. Store it.
    fmt.Println("id:", created.ID)
    fmt.Println("key:", created.APIKey)
}
```

## Read the last day of changes

```go
since := time.Now().Add(-24 * time.Hour)
resp, err := c.ListChanges(ctx, &client.ListChangesParams{Since: &since, Limit: 100})
if err != nil {
    log.Fatal(err)
}
for _, ch := range resp.Changes {
    fmt.Println(ch.ChangeType, ch.ServerName, ch.NewVersion)
}
```

## Manage one subscription

Calls on a single subscription need that subscription's key.

```go
sc := client.New("http://localhost:8080", client.WithAPIKey(os.Getenv("MCP_NOTIFY_KEY")))

if _, err := sc.PauseSubscription(ctx, id); err != nil {
    log.Fatal(err)
}

newName := "Renamed"
if _, err := sc.UpdateSubscription(ctx, id, &client.UpdateSubscriptionRequest{Name: &newName}); err != nil {
    log.Fatal(err)
}

if err := sc.DeleteSubscription(ctx, id); err != nil {
    log.Fatal(err)
}
```

## Handle errors and timeouts

```go
ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
defer cancel()

_, err := sc.GetSubscription(ctx, id)
var apiErr *client.Error
switch {
case errors.As(err, &apiErr) && apiErr.StatusCode == http.StatusUnauthorized:
    log.Println("wrong API key for this subscription")
case errors.As(err, &apiErr) && apiErr.StatusCode == http.StatusNotFound:
    log.Println("no such subscription")
case errors.Is(err, context.DeadlineExceeded):
    log.Println("request timed out")
case err != nil:
    log.Println(err)
}
```

## Use your own HTTP client

```go
hc := &http.Client{Timeout: 10 * time.Second}
c := client.New("http://localhost:8080", client.WithHTTPClient(hc))
```
