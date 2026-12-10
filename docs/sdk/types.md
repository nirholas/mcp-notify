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
| `VersionDetail` | `*VersionDetail` | `version_detail` |
| `Packages` | `[]Package` | `packages` |
| `Remotes` | `[]Remote` | `remotes` |
| `CreatedAt`, `UpdatedAt` | `time.Time` | `created_at`, `updated_at` |

`Repository` has `URL` and `Source`. `VersionDetail` has `Version` and `IsLatest`. `Package` has `RegistryType`, `Name`, `Version` and `URL`. `Remote` has `TransportType` and `URL`.

### Change

| Field | Type | JSON |
|-------|------|------|
| `ID` | `string` | `id` |
| `SnapshotID` | `string` | `snapshot_id` |
| `ServerName` | `string` | `server_name` |
| `ChangeType` | `string` | `change_type` (`new`, `updated`, `removed`) |
| `PreviousVersion` | `string` | `previous_version` |
| `NewVersion` | `string` | `new_version` |
| `FieldChanges` | `[]FieldChange` | `field_changes` |
| `Server` | `*Server` | `server` |
| `PreviousServer` | `*Server` | `previous_server` |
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
| `LastNotified` | `*time.Time` | `last_notified` |
| `APIKeyHint` | `string` | `api_key_hint` |
| `NotificationCount` | `int` | `notification_count` |

`SubscriptionFilter` has `Namespaces`, `Keywords`, `Servers`, `ChangeTypes` and `PackageTypes`, all `[]string`.

`Channel` has `Type string` and `Config map[string]interface{}`, which are what you send to create one. Responses add `ID`, `Enabled`, `SuccessCount`, `FailureCount`, `LastSuccess`, `LastFailure` and `LastError`; webhook URLs and secrets in `Config` come back masked. The config keys per channel type are listed in the [subscriptions API](../api/subscriptions.md#channel-types).

### Stats

`TotalSubscriptions`, `ActiveSubscriptions`, `TotalChanges`, `ChangesLast24h`, `TotalNotifications`, `ServerCount` and `PollIntervalSeconds` (all `int`), and `LastPollTime` (`time.Time`). These are the fields of `GET /api/v1/stats`.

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
| `ListServersResponse` | `Servers []Server`, `TotalCount int` (the daemon's `count`, the number of servers in this response) |
| `ListChangesResponse` | `Changes []Change`, `TotalCount int`, `NextCursor string` (the daemon sets neither a cursor nor pages) |

## Error

```go
type Error struct {
    StatusCode int
    Message    string
}
```
