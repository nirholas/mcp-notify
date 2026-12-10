package db_test

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nirholas/mcp-notify/internal/config"
	"github.com/nirholas/mcp-notify/internal/db"
	"github.com/nirholas/mcp-notify/pkg/types"
	"github.com/nirholas/mcp-notify/test/helpers"
)

func TestMain(m *testing.M) {
	code := m.Run()
	helpers.StopShared()
	os.Exit(code)
}

// migrationFiles lists the goose files the daemon embeds, in order.
func migrationFiles(t *testing.T) []string {
	t.Helper()
	files, err := filepath.Glob("migrations/*.sql")
	require.NoError(t, err)
	require.NotEmpty(t, files)
	return files
}

func openStore(t *testing.T, url string) *db.PostgresDB {
	t.Helper()
	store, err := db.New(context.Background(), config.DatabaseConfig{
		URL:             url,
		MaxConnections:  5,
		MaxIdleConns:    1,
		ConnMaxLifetime: 5 * time.Minute,
	})
	require.NoError(t, err)
	t.Cleanup(func() { store.Close() })
	return store
}

func connect(t *testing.T, url string) *pgx.Conn {
	t.Helper()
	conn, err := pgx.Connect(context.Background(), url)
	require.NoError(t, err)
	t.Cleanup(func() { conn.Close(context.Background()) })
	return conn
}

// seedParents inserts a subscription and a channel so a notification row has
// something to point at.
func seedParents(t *testing.T, conn *pgx.Conn) (subscriptionID, channelID uuid.UUID) {
	t.Helper()
	ctx := context.Background()
	subscriptionID, channelID = uuid.New(), uuid.New()
	_, err := conn.Exec(ctx, `INSERT INTO subscriptions (id, name) VALUES ($1, 'schema test')`, subscriptionID)
	require.NoError(t, err)
	_, err = conn.Exec(ctx, `INSERT INTO channels (id, subscription_id, type) VALUES ($1, $2, 'webhook')`, channelID, subscriptionID)
	require.NoError(t, err)
	return subscriptionID, channelID
}

// The daemon's schema is the goose files and nothing else, so a database it
// has migrated must say which goose version it is at.
func TestMigrateRecordsTheGooseVersion(t *testing.T) {
	url := helpers.NewDatabaseURL(t)
	store := openStore(t, url)
	require.NoError(t, store.Migrate(context.Background()))

	conn := connect(t, url)
	var version int64
	err := conn.QueryRow(context.Background(),
		`SELECT COALESCE(MAX(version_id), 0) FROM goose_db_version WHERE is_applied`).Scan(&version)
	require.NoError(t, err, "Migrate must run the goose files, which create goose_db_version")
	assert.EqualValues(t, len(migrationFiles(t)), version, "every embedded file must be applied")
}

// Running Migrate on every start must be safe, including when two daemons start
// together.
func TestMigrateTwiceChangesNothing(t *testing.T) {
	url := helpers.NewDatabaseURL(t)
	store := openStore(t, url)
	require.NoError(t, store.Migrate(context.Background()))
	require.NoError(t, store.Migrate(context.Background()))

	conn := connect(t, url)
	var applied int
	require.NoError(t, conn.QueryRow(context.Background(),
		`SELECT COUNT(*) FROM goose_db_version WHERE version_id > 0`).Scan(&applied))
	assert.Equal(t, len(migrationFiles(t)), applied)
}

// The code writes dead_letter notifications and creates telegram and teams
// channels. The schema Migrate builds has to accept every value the code can
// write, or the first such row fails at the database.
func TestMigratedSchemaAcceptsEveryValueTheCodeWrites(t *testing.T) {
	url := helpers.NewDatabaseURL(t)
	store := openStore(t, url)
	ctx := context.Background()
	require.NoError(t, store.Migrate(ctx))
	conn := connect(t, url)
	subscriptionID, channelID := seedParents(t, conn)

	for _, status := range []string{"pending", "sent", "failed", "dead_letter"} {
		_, err := conn.Exec(ctx,
			`INSERT INTO notifications (id, subscription_id, channel_id, status) VALUES ($1, $2, $3, $4)`,
			uuid.New(), subscriptionID, channelID, status)
		assert.NoError(t, err, "notification status %q", status)
	}

	for _, kind := range []types.ChannelType{
		types.ChannelDiscord, types.ChannelSlack, types.ChannelEmail, types.ChannelWebhook,
		types.ChannelRSS, types.ChannelTelegram, types.ChannelTeams,
	} {
		_, err := conn.Exec(ctx,
			`INSERT INTO channels (id, subscription_id, type) VALUES ($1, $2, $3)`,
			uuid.New(), subscriptionID, string(kind))
		assert.NoError(t, err, "channel type %q", kind)
	}

	// The constraints still guard against values the code never writes.
	_, err := conn.Exec(ctx,
		`INSERT INTO notifications (id, subscription_id, channel_id, status) VALUES ($1, $2, $3, 'bogus')`,
		uuid.New(), subscriptionID, channelID)
	assert.Error(t, err, "an unknown notification status must be refused")
	_, err = conn.Exec(ctx,
		`INSERT INTO channels (id, subscription_id, type) VALUES ($1, $2, 'carrier-pigeon')`,
		uuid.New(), subscriptionID)
	assert.Error(t, err, "an unknown channel type must be refused")
}

// Every table the store reads and writes must exist after Migrate, and no
// table nothing uses may be left behind.
func TestMigratedSchemaHasExactlyTheTablesTheStoreUses(t *testing.T) {
	url := helpers.NewDatabaseURL(t)
	store := openStore(t, url)
	require.NoError(t, store.Migrate(context.Background()))

	conn := connect(t, url)
	rows, err := conn.Query(context.Background(),
		`SELECT table_name FROM information_schema.tables
		 WHERE table_schema = 'public' AND table_type = 'BASE TABLE' ORDER BY table_name`)
	require.NoError(t, err)
	tables, err := pgx.CollectRows(rows, pgx.RowTo[string])
	require.NoError(t, err)
	assert.Equal(t,
		[]string{"changes", "channels", "goose_db_version", "notifications", "snapshots", "subscriptions"},
		tables)
}

// A database the previous daemon created (it built its tables on start-up and
// never recorded a goose version) must upgrade in place, keep its rows, and end
// up with the same schema as a fresh one.
func TestMigrateUpgradesADatabaseTheOldDaemonCreated(t *testing.T) {
	ctx := context.Background()
	url := helpers.NewDatabaseURL(t)
	conn := connect(t, url)

	legacy, err := os.ReadFile("testdata/legacy_schema.sql")
	require.NoError(t, err)
	for _, statement := range strings.Split(string(legacy), ";\n") {
		if strings.TrimSpace(statement) == "" {
			continue
		}
		_, err := conn.Exec(ctx, statement)
		require.NoError(t, err, statement)
	}
	subscriptionID, channelID := seedParents(t, conn)
	notificationID := uuid.New()
	_, err = conn.Exec(ctx,
		`INSERT INTO notifications (id, subscription_id, channel_id, status, attempts) VALUES ($1, $2, $3, 'sent', 2)`,
		notificationID, subscriptionID, channelID)
	require.NoError(t, err)

	store := openStore(t, url)
	require.NoError(t, store.Migrate(ctx), "an old database must upgrade without manual steps")

	var status string
	var attempts int
	require.NoError(t, conn.QueryRow(ctx,
		`SELECT status, attempts FROM notifications WHERE id = $1`, notificationID).Scan(&status, &attempts))
	assert.Equal(t, "sent", status)
	assert.Equal(t, 2, attempts)

	_, err = conn.Exec(ctx,
		`INSERT INTO notifications (id, subscription_id, channel_id, status) VALUES ($1, $2, $3, 'dead_letter')`,
		uuid.New(), subscriptionID, channelID)
	assert.NoError(t, err, "an upgraded database must accept dead_letter notifications")
	_, err = conn.Exec(ctx,
		`INSERT INTO channels (id, subscription_id, type) VALUES ($1, $2, 'telegram')`, uuid.New(), subscriptionID)
	assert.NoError(t, err, "an upgraded database must accept telegram channels")
	_, err = conn.Exec(ctx,
		`INSERT INTO notifications (id, subscription_id, channel_id, status) VALUES ($1, $2, $3, 'bogus')`,
		uuid.New(), subscriptionID, channelID)
	assert.Error(t, err, "an upgraded database must refuse unknown statuses like a fresh one")
}

// describeSchema lists every column, constraint and index of the public schema
// in a form that can be compared between two databases.
func describeSchema(t *testing.T, conn *pgx.Conn) []string {
	t.Helper()
	ctx := context.Background()
	var lines []string
	collect := func(query string) {
		rows, err := conn.Query(ctx, query)
		require.NoError(t, err)
		got, err := pgx.CollectRows(rows, pgx.RowTo[string])
		require.NoError(t, err)
		lines = append(lines, got...)
	}
	collect(`SELECT 'column ' || table_name || '.' || column_name || ' ' || data_type || ' null=' || is_nullable ||
	                ' default=' || COALESCE(column_default, '')
	         FROM information_schema.columns WHERE table_schema = 'public' ORDER BY 1`)
	collect(`SELECT 'constraint ' || conrelid::regclass || ' ' || conname || ' ' || pg_get_constraintdef(oid)
	         FROM pg_constraint WHERE connamespace = 'public'::regnamespace ORDER BY 1`)
	collect(`SELECT 'index ' || indexdef FROM pg_indexes WHERE schemaname = 'public' ORDER BY 1`)
	return lines
}

// Two databases built different ways must not end up with different schemas:
// that is the drift that let the files and the running code disagree.
func TestUpgradedDatabaseMatchesAFreshOne(t *testing.T) {
	ctx := context.Background()

	freshURL := helpers.NewDatabaseURL(t)
	require.NoError(t, openStore(t, freshURL).Migrate(ctx))

	oldURL := helpers.NewDatabaseURL(t)
	oldConn := connect(t, oldURL)
	legacy, err := os.ReadFile("testdata/legacy_schema.sql")
	require.NoError(t, err)
	for _, statement := range strings.Split(string(legacy), ";\n") {
		if strings.TrimSpace(statement) == "" {
			continue
		}
		_, err := oldConn.Exec(ctx, statement)
		require.NoError(t, err, statement)
	}
	require.NoError(t, openStore(t, oldURL).Migrate(ctx))

	assert.Equal(t, describeSchema(t, connect(t, freshURL)), describeSchema(t, oldConn),
		"a database upgraded from the old start-up schema must match a freshly migrated one")
}

// The Makefile's migrate-down is only worth shipping if every file can be
// rolled back and applied again.
func TestEveryMigrationRollsBackAndReapplies(t *testing.T) {
	ctx := context.Background()
	url := helpers.NewDatabaseURL(t)
	sqlDB, err := sql.Open("pgx", url)
	require.NoError(t, err)
	t.Cleanup(func() { sqlDB.Close() })

	provider, err := goose.NewProvider(goose.DialectPostgres, sqlDB, os.DirFS("migrations"))
	require.NoError(t, err)

	applied, err := provider.Up(ctx)
	require.NoError(t, err)
	require.Len(t, applied, len(migrationFiles(t)))

	rolledBack, err := provider.DownTo(ctx, 0)
	require.NoError(t, err)
	require.Len(t, rolledBack, len(applied), "every migration needs a working Down")

	var tables int
	require.NoError(t, sqlDB.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM information_schema.tables
		 WHERE table_schema = 'public' AND table_name <> 'goose_db_version'`).Scan(&tables))
	assert.Zero(t, tables, "rolling everything back must leave no tables behind")

	_, err = provider.Up(ctx)
	require.NoError(t, err, "the files must apply again after a full rollback")
}
