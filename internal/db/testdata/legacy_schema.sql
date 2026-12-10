-- The schema every daemon before the goose migrations created on start-up.
-- Kept verbatim so the upgrade test starts from a database the way the old
-- daemon left it.

CREATE TABLE IF NOT EXISTS snapshots (
    id UUID PRIMARY KEY,
    timestamp TIMESTAMPTZ NOT NULL,
    server_count INTEGER NOT NULL,
    hash TEXT NOT NULL,
    servers_data JSONB,
    created_at TIMESTAMPTZ DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_snapshots_timestamp ON snapshots(timestamp DESC);

CREATE TABLE IF NOT EXISTS changes (
    id UUID PRIMARY KEY,
    snapshot_id UUID REFERENCES snapshots(id),
    server_name TEXT NOT NULL,
    change_type TEXT NOT NULL,
    previous_version TEXT,
    new_version TEXT,
    field_changes JSONB,
    server_data JSONB,
    previous_server_data JSONB,
    detected_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_changes_detected_at ON changes(detected_at DESC);

CREATE INDEX IF NOT EXISTS idx_changes_server_name ON changes(server_name);

CREATE TABLE IF NOT EXISTS subscriptions (
    id UUID PRIMARY KEY,
    name TEXT NOT NULL,
    description TEXT,
    filters JSONB NOT NULL DEFAULT '{}',
    status TEXT NOT NULL DEFAULT 'active',
    api_key_hash TEXT,
    api_key_hint TEXT,
    notification_count INTEGER DEFAULT 0,
    last_reset TIMESTAMPTZ DEFAULT NOW(),
    last_notified TIMESTAMPTZ,
    created_at TIMESTAMPTZ DEFAULT NOW(),
    updated_at TIMESTAMPTZ DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_subscriptions_status ON subscriptions(status);

CREATE INDEX IF NOT EXISTS idx_subscriptions_api_key ON subscriptions(api_key_hash);

CREATE TABLE IF NOT EXISTS channels (
    id UUID PRIMARY KEY,
    subscription_id UUID REFERENCES subscriptions(id) ON DELETE CASCADE,
    type TEXT NOT NULL,
    config JSONB NOT NULL DEFAULT '{}',
    enabled BOOLEAN DEFAULT true,
    success_count INTEGER DEFAULT 0,
    failure_count INTEGER DEFAULT 0,
    last_success TIMESTAMPTZ,
    last_failure TIMESTAMPTZ,
    last_error TEXT,
    created_at TIMESTAMPTZ DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_channels_subscription ON channels(subscription_id);

CREATE TABLE IF NOT EXISTS notifications (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    subscription_id UUID REFERENCES subscriptions(id) ON DELETE CASCADE,
    channel_id UUID REFERENCES channels(id) ON DELETE CASCADE,
    change_id UUID REFERENCES changes(id),
    status TEXT NOT NULL DEFAULT 'pending',
    attempts INTEGER DEFAULT 0,
    next_retry TIMESTAMPTZ,
    sent_at TIMESTAMPTZ,
    error TEXT,
    created_at TIMESTAMPTZ DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_notifications_status ON notifications(status);

CREATE INDEX IF NOT EXISTS idx_notifications_subscription ON notifications(subscription_id);

