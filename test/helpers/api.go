package helpers

import (
	"context"
	"net/http/httptest"
	"net/url"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/nirholas/mcp-notify/internal/api"
	"github.com/nirholas/mcp-notify/internal/config"
	"github.com/nirholas/mcp-notify/internal/db"
	"github.com/nirholas/mcp-notify/internal/notifier"
	"github.com/nirholas/mcp-notify/internal/registry"
	"github.com/nirholas/mcp-notify/internal/subscription"
	"github.com/nirholas/mcp-notify/pkg/types"
)

// APIEnv is the real daemon API served in-process: the production router, the
// production subscription manager and dispatcher, and the production Postgres
// store running in a throwaway container. Nothing in it is a stand-in.
type APIEnv struct {
	// URL is the base URL of the running server (no trailing slash).
	URL string
	// DB is the store behind the API, for seeding data the API cannot create
	// (the poller writes changes in production).
	DB db.Database
	// Manager is the subscription manager the API uses.
	Manager *subscription.Manager
	// DatabaseURL is the connection URL of the database behind DB, for tests
	// that open their own connections to it.
	DatabaseURL string
}

var (
	sharedMu  sync.Mutex
	sharedPG  *PostgresContainer
	sharedUse int
)

// StartAPI starts the real API for one test. Containers are slow to start, so
// a test binary shares one Postgres between its tests; every test gets its own
// database inside it, so tests never see each other's rows. The environment is
// torn down by t.Cleanup. allowPrivateTargets lets channels point at loopback
// receivers, which is how tests observe real deliveries.
//
// With -short the test is skipped, because Docker is required.
func StartAPI(t *testing.T, allowPrivateTargets bool) *APIEnv {
	t.Helper()
	return StartAPIWith(t, APIOptions{AllowPrivateTargets: allowPrivateTargets})
}

// APIOptions tunes the API started by StartAPIWith.
type APIOptions struct {
	// AllowPrivateTargets lets channels point at loopback receivers.
	AllowPrivateTargets bool
	// RegistryURL is the MCP Registry the API reads servers from. Leave it
	// empty for tests that never touch the /servers routes.
	RegistryURL string
}

// StartAPIWith is StartAPI with options.
func StartAPIWith(t *testing.T, opts APIOptions) *APIEnv {
	t.Helper()
	allowPrivateTargets := opts.AllowPrivateTargets
	if testing.Short() {
		t.Skip("needs Docker for the Postgres store; skipped with -short")
	}

	pg := acquirePostgres(t)
	dbName := "t_" + uuid.NewString()[:8]
	createDatabase(t, pg, dbName)

	ctx := context.Background()
	databaseURL := swapDatabase(pg.URL, dbName)
	store, err := db.New(ctx, config.DatabaseConfig{
		URL:             databaseURL,
		MaxConnections:  5,
		MaxIdleConns:    2,
		ConnMaxLifetime: 5 * time.Minute,
	})
	if err != nil {
		t.Fatalf("connect to test database: %v", err)
	}
	if err := store.Migrate(ctx); err != nil {
		store.Close()
		t.Fatalf("migrate test database: %v", err)
	}

	cache := db.NewNullCache()
	mgr := subscription.NewManager(store, cache)
	notifications := config.NotificationsConfig{
		AllowPrivateTargets: allowPrivateTargets,
		// Webhooks are on by default in the daemon, so they are on here.
		Webhook: config.WebhookConfig{Enabled: true, Timeout: 10 * time.Second, MaxBodySize: 1 << 20},
	}
	dispatcher, err := notifier.NewDispatcher(notifications, store)
	if err != nil {
		store.Close()
		t.Fatalf("build dispatcher: %v", err)
	}

	var registryClient *registry.Client
	if opts.RegistryURL != "" {
		registryClient = registry.NewClient(config.RegistryConfig{
			URL:           opts.RegistryURL,
			Timeout:       10 * time.Second,
			RetryAttempts: 0,
			UserAgent:     "mcp-notify-test",
		})
	}

	srv := api.NewServer(api.Config{
		RegistryClient:      registryClient,
		Database:            store,
		Cache:               cache,
		SubscriptionMgr:     mgr,
		ChannelTester:       dispatcher,
		ChannelChecker:      dispatcher,
		AllowPrivateTargets: allowPrivateTargets,
		Version:             "test",
	})
	ts := httptest.NewServer(srv.Router())

	t.Cleanup(func() {
		ts.Close()
		store.Close()
		releasePostgres()
	})

	return &APIEnv{URL: ts.URL, DB: store, Manager: mgr, DatabaseURL: databaseURL}
}

// SeedChange stores a change as the poller would.
func (e *APIEnv) SeedChange(t *testing.T, serverName, description string, kind types.ChangeType, detectedAt time.Time) types.Change {
	t.Helper()
	snapshot := types.Snapshot{ID: uuid.New(), Timestamp: detectedAt, Servers: map[string]types.Server{}, Hash: uuid.NewString()}
	if err := e.DB.SaveSnapshot(context.Background(), &snapshot); err != nil {
		t.Fatalf("seed snapshot: %v", err)
	}
	change := types.Change{
		ID:         uuid.New(),
		SnapshotID: snapshot.ID,
		ServerName: serverName,
		ChangeType: kind,
		DetectedAt: detectedAt,
		Server:     &types.Server{Name: serverName, Description: description},
	}
	if err := e.DB.SaveChange(context.Background(), &change); err != nil {
		t.Fatalf("seed change: %v", err)
	}
	return change
}

// NewDatabaseURL creates an empty database inside the shared Postgres
// container and returns its connection URL. Nothing has been migrated in it, so
// it is the starting point for tests of the schema itself. The container is
// shared like the one behind StartAPI, so call StopShared from TestMain.
//
// With -short the test is skipped, because Docker is required.
func NewDatabaseURL(t *testing.T) string {
	t.Helper()
	if testing.Short() {
		t.Skip("needs Docker for Postgres; skipped with -short")
	}
	pg := acquirePostgres(t)
	t.Cleanup(releasePostgres)
	name := "t_" + uuid.NewString()[:8]
	createDatabase(t, pg, name)
	return swapDatabase(pg.URL, name)
}

func acquirePostgres(t *testing.T) *PostgresContainer {
	t.Helper()
	sharedMu.Lock()
	defer sharedMu.Unlock()
	if sharedPG == nil {
		pg, cleanup := StartPostgres(t)
		sharedPG = pg
		stopShared = cleanup
	}
	sharedUse++
	return sharedPG
}

var stopShared func()

func releasePostgres() {
	sharedMu.Lock()
	defer sharedMu.Unlock()
	sharedUse--
}

// StopShared terminates the Postgres container shared by StartAPI. Call it from
// TestMain after m.Run so the container does not outlive the test binary.
func StopShared() {
	sharedMu.Lock()
	defer sharedMu.Unlock()
	if stopShared != nil {
		stopShared()
		stopShared = nil
		sharedPG = nil
	}
}

// createDatabase makes an empty database inside the shared container.
func createDatabase(t *testing.T, pg *PostgresContainer, name string) {
	t.Helper()
	ctx := context.Background()
	conn, err := pgx.Connect(ctx, pg.URL)
	if err != nil {
		t.Fatalf("connect to postgres: %v", err)
	}
	defer conn.Close(ctx)
	if _, err := conn.Exec(ctx, "CREATE DATABASE "+pgx.Identifier{name}.Sanitize()); err != nil {
		t.Fatalf("create database %s: %v", name, err)
	}
}

// swapDatabase returns a connection URL for another database on the same server.
func swapDatabase(rawURL, name string) string {
	u, err := url.Parse(rawURL)
	if err != nil {
		panic(err)
	}
	u.Path = "/" + name
	return u.String()
}
