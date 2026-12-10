// Package main provides the entry point for the MCP Notify server.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/rs/zerolog"
	"github.com/rs/zerolog/log"
	"golang.org/x/sync/errgroup"

	apispec "github.com/nirholas/mcp-notify/api"
	"github.com/nirholas/mcp-notify/internal/api"
	"github.com/nirholas/mcp-notify/internal/api/handlers"
	"github.com/nirholas/mcp-notify/internal/config"
	"github.com/nirholas/mcp-notify/internal/db"
	"github.com/nirholas/mcp-notify/internal/leader"
	"github.com/nirholas/mcp-notify/internal/notifier"
	"github.com/nirholas/mcp-notify/internal/poller"
	"github.com/nirholas/mcp-notify/internal/registry"
	"github.com/nirholas/mcp-notify/internal/scheduler"
	"github.com/nirholas/mcp-notify/internal/subscription"
	"github.com/nirholas/mcp-notify/internal/telemetry"
)

// Version information (set via ldflags)
var (
	Version   = "dev"
	Commit    = "unknown"
	BuildDate = "unknown"
)

// retryLoopInterval is how often the daemon looks for notifications whose
// retry time has arrived.
const retryLoopInterval = 5 * time.Second

func main() {
	configPath, err := parseArgs(os.Args[1:], os.Stderr)
	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			os.Exit(0)
		}
		os.Exit(2)
	}
	config.SetConfigFile(configPath)

	// Initialize logging
	setupLogging()

	log.Info().
		Str("version", Version).
		Str("commit", Commit).
		Str("build_date", BuildDate).
		Msg("Starting MCP Notify")

	// Load configuration
	cfg, err := config.Load()
	if err != nil {
		log.Fatal().Err(err).Msg("Failed to load configuration")
	}

	// Set log level from config
	setLogLevel(cfg.LogLevel)

	// Create root context with cancellation
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	// Handle shutdown signals
	go handleShutdown(cancel)

	// Run the application
	if err := run(ctx, cfg); err != nil {
		log.Fatal().Err(err).Msg("Application error")
	}

	log.Info().Msg("MCP Notify shutdown complete")
}

func run(ctx context.Context, cfg *config.Config) error {
	// Initialize telemetry
	telemetryShutdown, err := telemetry.Setup(ctx, cfg.Telemetry)
	if err != nil {
		return fmt.Errorf("failed to setup telemetry: %w", err)
	}
	defer telemetryShutdown(context.Background())

	// Initialize database
	database, err := db.New(ctx, cfg.Database)
	if err != nil {
		return fmt.Errorf("failed to connect to database: %w", err)
	}
	defer database.Close()

	// Run migrations
	if err := database.Migrate(ctx); err != nil {
		return fmt.Errorf("failed to run migrations: %w", err)
	}

	// Initialize Redis (optional)
	var cache db.Cache
	if cfg.Redis.URL != "" {
		cache, err = db.NewRedisCache(ctx, cfg.Redis)
		if err != nil {
			log.Warn().Err(err).Msg("Failed to connect to Redis, continuing without cache")
		} else {
			defer cache.Close()
		}
	}

	// Initialize registry client
	registryClient := registry.NewClient(cfg.Registry)

	// Initialize subscription manager
	subscriptionMgr := subscription.NewManager(database, cache)

	// Initialize notification dispatcher
	dispatcher, err := notifier.NewDispatcher(cfg.Notifications, database)
	if err != nil {
		return fmt.Errorf("failed to create notification dispatcher: %w", err)
	}

	// Initialize poller
	registryPoller := poller.New(poller.Config{
		Client:          registryClient,
		Database:        database,
		Cache:           cache,
		Dispatcher:      dispatcher,
		SubscriptionMgr: subscriptionMgr,
		PollInterval:    cfg.Registry.PollInterval,
	})

	// Initialize scheduler for digest emails
	digestScheduler := scheduler.NewDigestScheduler(scheduler.Config{
		Database:   database,
		Dispatcher: dispatcher,
	})

	// Initialize API server
	apiServer := api.NewServer(api.Config{
		Host:            cfg.Server.Host,
		Port:            cfg.Server.Port,
		Database:        database,
		Cache:           cache,
		SubscriptionMgr: subscriptionMgr,
		RegistryClient:  registryClient,
		CORS:            cfg.Server.CORS,
		Version:         Version,
		OpenAPISpec:     apispec.OpenAPISpec,
		PollInterval:    cfg.Registry.PollInterval,
		ChannelTester:   dispatcher,
		ChannelChecker:  dispatcher,

		AllowPrivateTargets: cfg.Notifications.AllowPrivateTargets,
		Feed: handlers.FeedConfig{
			Disabled:     !cfg.Notifications.RSS.Enabled,
			ItemsPerFeed: cfg.Notifications.RSS.ItemsPerFeed,
			Title:        cfg.Notifications.RSS.Title,
			Description:  cfg.Notifications.RSS.Description,
			BaseURL:      cfg.Notifications.RSS.BaseURL,
		},
	})

	// Start all components using errgroup
	g, gCtx := errgroup.WithContext(ctx)

	// The registry poller, the retry loop and the digest scheduler must run
	// on one replica only, or every change would be announced once per
	// replica. Every replica competes for a PostgreSQL advisory lock; the one
	// that holds it runs the three, and another takes over if it stops. All
	// replicas serve the API.
	elector := leader.New(leader.Config{URL: cfg.Database.URL})
	g.Go(func() error {
		return elector.Run(gCtx,
			func(ctx context.Context) error {
				log.Info().Msg("Starting registry poller")
				return registryPoller.Run(ctx)
			},
			// Send failed notifications again from the notifications table
			func(ctx context.Context) error {
				return dispatcher.RunRetryLoop(ctx, retryLoopInterval)
			},
			func(ctx context.Context) error {
				return digestScheduler.Run(ctx)
			},
		)
	})

	// Start API server
	g.Go(func() error {
		log.Info().
			Str("host", cfg.Server.Host).
			Int("port", cfg.Server.Port).
			Msg("Starting API server")
		return apiServer.Run(gCtx)
	})

	// Start metrics server (if enabled)
	if cfg.Telemetry.Metrics.Enabled {
		g.Go(func() error {
			log.Info().
				Int("port", cfg.Telemetry.Metrics.Port).
				Msg("Starting metrics server")
			return telemetry.RunMetricsServer(gCtx, cfg.Telemetry.Metrics.Port)
		})
	}

	// Wait for all goroutines
	return componentsResult(ctx, g.Wait())
}

// componentsResult turns what the components returned into the outcome of the
// run. When shutdown was requested (ctx is the root context, which a signal
// cancels), every component stops by returning the context error or
// http.ErrServerClosed, and that is a clean stop: reporting it as an error
// makes every rollout on Kubernetes or Cloud Run look like a crash. A failure
// of a component, and a shutdown that did not finish in time (a deadline
// error from the HTTP servers), stay errors.
func componentsResult(ctx context.Context, err error) error {
	if err == nil {
		return nil
	}
	if ctx.Err() != nil && (errors.Is(err, context.Canceled) || errors.Is(err, http.ErrServerClosed)) {
		log.Info().Msg("Shutdown requested, all components stopped")
		return nil
	}
	return fmt.Errorf("component error: %w", err)
}

func setupLogging() {
	// Configure zerolog
	zerolog.TimeFieldFormat = time.RFC3339
	zerolog.DurationFieldUnit = time.Millisecond

	// Pretty logging for development
	if os.Getenv("MCP_WATCH_ENV") != "production" {
		log.Logger = log.Output(zerolog.ConsoleWriter{
			Out:        os.Stderr,
			TimeFormat: "15:04:05",
		})
	}
}

func setLogLevel(level string) {
	switch level {
	case "debug":
		zerolog.SetGlobalLevel(zerolog.DebugLevel)
	case "info":
		zerolog.SetGlobalLevel(zerolog.InfoLevel)
	case "warn":
		zerolog.SetGlobalLevel(zerolog.WarnLevel)
	case "error":
		zerolog.SetGlobalLevel(zerolog.ErrorLevel)
	default:
		zerolog.SetGlobalLevel(zerolog.InfoLevel)
	}
}

func handleShutdown(cancel context.CancelFunc) {
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)

	sig := <-sigCh
	log.Info().Str("signal", sig.String()).Msg("Received shutdown signal")
	cancel()
}
