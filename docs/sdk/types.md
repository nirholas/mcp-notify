---
title: Types
description: Structs exported by the Go client
---

# Types

All types are in package `client` and carry the JSON tags shown. Fields marked `omitempty` are left out when empty.

## Models

### Server

| Field | Type | JSON |
|-------|------|------|
| `Name` | `string` | `name` |
| `Description` | `string` | `description` |
| `Repository` | `*Repository` | `repository` |
| `Version` | `*VersionDetail` | `version_detail` |
| `License` | `string` | `license` |
| `Links` | `map[string]string` | `links` |

`Repository` has `URL`, `Stars` and `Forks`. `VersionDetail` has `Version` and `Tag`. The daemon's own server model also carries `packages`, `remotes`, `created_at` and `updated_at`, which this struct does not decode.

### Change

| Field | Type | JSON |
|-------|------|------|
| `ID` | `string` | `id` |
| `ServerName` | `string` | `server_name` |
| `ChangeType` | `string` | `change_type` (`new`, `updated`, `removed`) |
| `PreviousVersion` | `string` | `previous_version` |
| `NewVersion` | `string` | `new_version` |
| `FieldChanges` | `[]FieldChange` | `field_changes` |
| `Server` | `*Server` | `server` |
| `DetectedAt` | `time.Time` | `detected_at` |

`FieldChange` has `Field string`, `OldValue interface{}` and `NewValue interface{}`.

### Subscription

| Field | Type | JSON |
|-------|------|------|
| `ID` | `string` | `id` |
| `Name` | `string` | `name` |
| `Description` | `string` | `description` |
| `Filters` | `SubscriptionFilter` | `filters` |
| `Channels` | `[]Channel` | `channels` |
| `Status` | `string` | `status` (`active`, `paused`) |
| `CreatedAt`, `UpdatedAt` | `time.Time` | `created_at`, `updated_at` |

`SubscriptionFilter` has `Namespaces`, `Keywords` and `ChangeTypes`, all `[]string`.

`Channel` has `Type string` and `Config map[string]interface{}`. The config keys per channel type are listed in the [subscriptions API](../api/subscriptions.md#channel-types).

### Stats

`TotalServers`, `TotalChanges`, `TotalSubscriptions`, `ChangesToday`, `ChangesThisWeek` (all `int`). See the [known mismatches](index.md#known-mismatches-with-the-daemon): the daemon uses different field names.

## Requests

| Type | Fields |
|------|--------|
| `CreateSubscriptionRequest` | `Name`, `Description`, `Filters SubscriptionFilter`, `Channels []Channel` |
| `UpdateSubscriptionRequest` | `Name *string`, `Description *string`, `Filters *SubscriptionFilter`, `Channels []Channel`. Channels, when given, replace the existing ones |
| `ListChangesParams` | `Since *time.Time`, `Server string`, `Type string`, `Limit int` |

## Responses

| Type | Fields |
|------|--------|
| `CreateSubscriptionResponse` | embeds `Subscription`, plus `APIKey string` |
| `ListSubscriptionsResponse` | `Subscriptions []Subscription`, `TotalCount int` (the daemon's `total`, always 1 for a key) |
| `ListServersResponse` | `Servers []Server`, `TotalCount int` |
| `ListChangesResponse` | `Changes []Change`, `TotalCount int`, `NextCursor string` (the daemon sets neither a cursor nor pages) |

## Error

```go
type Error struct {
    StatusCode int
    Message    string
}
```
