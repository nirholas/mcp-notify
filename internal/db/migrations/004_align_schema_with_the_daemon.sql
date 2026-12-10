-- +goose Up
-- +goose StatementBegin

-- This file makes the goose files the one description of the schema. The daemon
-- used to build its tables itself on start-up, with looser rules than 001, so
-- two kinds of database exist: ones made by these files, and ones made by that
-- older start-up code. Everything below is written to leave both in the same
-- final shape.

-- Notification statuses the delivery code writes. dead_letter is the final
-- state of a notification that used up its retries.
ALTER TABLE notifications DROP CONSTRAINT IF EXISTS notifications_status_check;
ALTER TABLE notifications ADD CONSTRAINT notifications_status_check
    CHECK (status IN ('pending', 'sent', 'failed', 'dead_letter'));

-- Every channel type the API accepts. 001 predates telegram and teams.
ALTER TABLE channels DROP CONSTRAINT IF EXISTS channels_type_check;
ALTER TABLE channels ADD CONSTRAINT channels_type_check
    CHECK (type IN ('discord', 'slack', 'email', 'webhook', 'rss', 'telegram', 'teams'));

-- Rules databases from the old start-up code never had.
ALTER TABLE changes DROP CONSTRAINT IF EXISTS changes_change_type_check;
ALTER TABLE changes ADD CONSTRAINT changes_change_type_check
    CHECK (change_type IN ('new', 'updated', 'removed'));

ALTER TABLE subscriptions DROP CONSTRAINT IF EXISTS subscriptions_status_check;
ALTER TABLE subscriptions ADD CONSTRAINT subscriptions_status_check
    CHECK (status IN ('active', 'paused', 'expired'));

-- Foreign keys: removing a snapshot or a change must not be blocked by the rows
-- that point at it.
ALTER TABLE changes DROP CONSTRAINT IF EXISTS changes_snapshot_id_fkey;
ALTER TABLE changes ADD CONSTRAINT changes_snapshot_id_fkey
    FOREIGN KEY (snapshot_id) REFERENCES snapshots(id) ON DELETE SET NULL;

ALTER TABLE notifications DROP CONSTRAINT IF EXISTS notifications_change_id_fkey;
ALTER TABLE notifications ADD CONSTRAINT notifications_change_id_fkey
    FOREIGN KEY (change_id) REFERENCES changes(id) ON DELETE SET NULL;

-- Columns the old start-up code left nullable or without a default. A row with
-- no owner cannot be reached through the API and is removed; a missing counter,
-- flag or timestamp takes its default.
DELETE FROM notifications WHERE subscription_id IS NULL OR channel_id IS NULL;
DELETE FROM channels WHERE subscription_id IS NULL;

ALTER TABLE snapshots ALTER COLUMN server_count SET DEFAULT 0;

DO $$
DECLARE
    target RECORD;
BEGIN
    FOR target IN
        SELECT * FROM (VALUES
            ('snapshots', 'created_at'),
            ('changes', 'created_at'),
            ('subscriptions', 'notification_count'),
            ('subscriptions', 'last_reset'),
            ('subscriptions', 'created_at'),
            ('subscriptions', 'updated_at'),
            ('channels', 'enabled'),
            ('channels', 'success_count'),
            ('channels', 'failure_count'),
            ('channels', 'created_at'),
            ('notifications', 'attempts'),
            ('notifications', 'created_at')
        ) AS columns(table_name, column_name)
    LOOP
        EXECUTE format('UPDATE %I SET %I = DEFAULT WHERE %I IS NULL',
            target.table_name, target.column_name, target.column_name);
        EXECUTE format('ALTER TABLE %I ALTER COLUMN %I SET NOT NULL',
            target.table_name, target.column_name);
    END LOOP;
END
$$;

ALTER TABLE channels ALTER COLUMN subscription_id SET NOT NULL;
ALTER TABLE notifications ALTER COLUMN subscription_id SET NOT NULL;
ALTER TABLE notifications ALTER COLUMN channel_id SET NOT NULL;

-- Indexes the old start-up code named differently from 002. 002 already created
-- the same indexes under its own names.
DROP INDEX IF EXISTS idx_subscriptions_api_key;
DROP INDEX IF EXISTS idx_channels_subscription;
DROP INDEX IF EXISTS idx_notifications_subscription;

-- 003 added digest bookkeeping that no code ever read or wrote. Digests are
-- sent by the scheduler from fixed time windows, so these are dead weight.
DROP TABLE IF EXISTS digest_items;
DROP TABLE IF EXISTS digest_batches;
ALTER TABLE subscriptions DROP COLUMN IF EXISTS last_digest_hourly;
ALTER TABLE subscriptions DROP COLUMN IF EXISTS last_digest_daily;
ALTER TABLE subscriptions DROP COLUMN IF EXISTS last_digest_weekly;

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin

-- Put back what 003 had. The digest tables come back empty: nothing ever
-- wrote to them.
ALTER TABLE subscriptions ADD COLUMN IF NOT EXISTS last_digest_hourly TIMESTAMPTZ;
ALTER TABLE subscriptions ADD COLUMN IF NOT EXISTS last_digest_daily TIMESTAMPTZ;
ALTER TABLE subscriptions ADD COLUMN IF NOT EXISTS last_digest_weekly TIMESTAMPTZ;

CREATE TABLE IF NOT EXISTS digest_batches (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    subscription_id UUID NOT NULL REFERENCES subscriptions(id) ON DELETE CASCADE,
    channel_id UUID NOT NULL REFERENCES channels(id) ON DELETE CASCADE,
    frequency TEXT NOT NULL CHECK (frequency IN ('hourly', 'daily', 'weekly')),
    status TEXT NOT NULL DEFAULT 'collecting' CHECK (status IN ('collecting', 'sending', 'sent', 'failed')),
    change_count INTEGER NOT NULL DEFAULT 0,
    scheduled_for TIMESTAMPTZ NOT NULL,
    sent_at TIMESTAMPTZ,
    error TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS digest_items (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    batch_id UUID NOT NULL REFERENCES digest_batches(id) ON DELETE CASCADE,
    change_id UUID NOT NULL REFERENCES changes(id) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE(batch_id, change_id)
);

CREATE INDEX IF NOT EXISTS idx_digest_batches_subscription_id ON digest_batches(subscription_id);
CREATE INDEX IF NOT EXISTS idx_digest_batches_channel_id ON digest_batches(channel_id);
CREATE INDEX IF NOT EXISTS idx_digest_batches_status ON digest_batches(status);
CREATE INDEX IF NOT EXISTS idx_digest_batches_scheduled_for ON digest_batches(scheduled_for);
CREATE INDEX IF NOT EXISTS idx_digest_batches_ready ON digest_batches(status, scheduled_for)
    WHERE status = 'collecting';
CREATE INDEX IF NOT EXISTS idx_digest_items_batch_id ON digest_items(batch_id);
CREATE INDEX IF NOT EXISTS idx_digest_items_change_id ON digest_items(change_id);

-- Constraints back to their 001 definitions. A dead_letter notification has no
-- place in the old list, so it reads as failed, which is what it is. Channels
-- of the newer types stay as they are: the narrower rule only applies to rows
-- written from now on.
UPDATE notifications SET status = 'failed' WHERE status = 'dead_letter';
ALTER TABLE notifications DROP CONSTRAINT IF EXISTS notifications_status_check;
ALTER TABLE notifications ADD CONSTRAINT notifications_status_check
    CHECK (status IN ('pending', 'sent', 'failed'));

ALTER TABLE channels DROP CONSTRAINT IF EXISTS channels_type_check;
ALTER TABLE channels ADD CONSTRAINT channels_type_check
    CHECK (type IN ('discord', 'slack', 'email', 'webhook', 'rss')) NOT VALID;

-- +goose StatementEnd
