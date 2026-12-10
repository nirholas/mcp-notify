// Package leader lets several daemons share one database while only one of
// them does the background work. Every replica serves the API, but the registry
// poller, the notification retry loop and the digest scheduler must run once:
// two pollers would each find the same changes and notify every subscriber
// twice.
//
// The election is a PostgreSQL session-level advisory lock held on a dedicated
// connection. The replica that holds the lock is the leader. The lock belongs to
// the connection, so the server drops it the moment that connection ends, for
// any reason: the process stops, the host dies, the network is cut. A standby
// keeps trying and takes over within one Interval.
package leader

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/rs/zerolog/log"
	"golang.org/x/sync/errgroup"
)

// LockKey is the advisory lock every replica competes for. It is the ASCII
// bytes of "mcpnotif". Advisory locks are scoped to one database, so
// unrelated deployments on one server do not collide.
const LockKey int64 = 0x6d63706e6f746966

// ApplicationName labels the dedicated connection in pg_stat_activity, so an
// operator can see which backend holds the lock.
const ApplicationName = "mcp-notify-leader"

// DefaultInterval is how often a standby tries for the lock and how often the
// leader checks that it still holds it.
const DefaultInterval = 5 * time.Second

// Config configures an Elector.
type Config struct {
	// URL is the PostgreSQL connection URL. Connect to the server directly:
	// a pooler in transaction mode hands the lock to whichever client it
	// reuses the session for, which breaks the election.
	URL string
	// Interval is the standby retry and leader check period. Zero means
	// DefaultInterval.
	Interval time.Duration
}

// Elector competes for leadership and runs work while it leads.
type Elector struct {
	url      string
	interval time.Duration
	leading  atomic.Bool
}

// New returns an Elector.
func New(cfg Config) *Elector {
	interval := cfg.Interval
	if interval <= 0 {
		interval = DefaultInterval
	}
	return &Elector{url: cfg.URL, interval: interval}
}

// IsLeader reports whether this replica currently holds the lock.
func (e *Elector) IsLeader() bool { return e.leading.Load() }

// Run blocks until ctx ends, running the workers together for as long as this
// replica holds the lock. When the lock is lost the workers' context is
// cancelled, Run waits for them to return, and then competes again, so a
// replica never works without the lock. The workers are started afresh on each
// term and must return when their context ends.
//
// Run returns ctx's error when ctx ends. It returns a worker's error when a
// worker fails while this replica still leads, after stopping the others and
// releasing the lock. Failing to reach the database is not an error: the
// replica stays on standby and tries again.
func (e *Elector) Run(ctx context.Context, workers ...func(context.Context) error) error {
	var lastProblem string
	for {
		err := e.session(ctx, workers)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil {
			var failure *workerError
			if errors.As(err, &failure) {
				return failure.err
			}
			if problem := err.Error(); problem != lastProblem {
				log.Warn().Err(err).Msg("Leader election: no database connection, staying on standby")
				lastProblem = problem
			}
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(e.interval):
		}
	}
}

// workerError marks an error that came from a worker rather than from the
// election, so Run can tell the two apart.
type workerError struct{ err error }

func (w *workerError) Error() string { return w.err.Error() }
func (w *workerError) Unwrap() error { return w.err }

// session holds one connection. It waits on standby until the lock is won,
// leads until the lock or the connection is lost, and always releases both.
func (e *Elector) session(ctx context.Context, workers []func(context.Context) error) error {
	cfg, err := pgx.ParseConfig(e.url)
	if err != nil {
		return fmt.Errorf("parse database URL: %w", err)
	}
	cfg.RuntimeParams["application_name"] = ApplicationName
	conn, err := pgx.ConnectConfig(ctx, cfg)
	if err != nil {
		return fmt.Errorf("connect: %w", err)
	}
	defer release(conn)

	ticker := time.NewTicker(e.interval)
	defer ticker.Stop()
	for {
		var got bool
		if err := conn.QueryRow(e.bound(ctx), "SELECT pg_try_advisory_lock($1)", LockKey).Scan(&got); err != nil {
			return fmt.Errorf("try advisory lock: %w", err)
		}
		if got {
			return e.lead(ctx, conn, workers)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}
	}
}

// lead runs the workers until the lock is lost, a worker fails or ctx ends.
func (e *Elector) lead(ctx context.Context, conn *pgx.Conn, workers []func(context.Context) error) error {
	log.Info().Msg("Leader election: this replica is the leader and runs the poller, retry loop and digest scheduler")
	e.leading.Store(true)
	defer e.leading.Store(false)

	termCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	var (
		mu     sync.Mutex
		failed error
	)
	g, gCtx := errgroup.WithContext(termCtx)
	for _, w := range workers {
		g.Go(func() error {
			err := w(gCtx)
			if err != nil && termCtx.Err() == nil {
				mu.Lock()
				if failed == nil {
					failed = err
				}
				mu.Unlock()
			}
			return err
		})
	}

	// The connection is not safe for concurrent use: the checker below is
	// its only user until it has returned, after which release may use it.
	lost := make(chan error, 1)
	checked := make(chan struct{})
	go func() {
		defer close(checked)
		ticker := time.NewTicker(e.interval)
		defer ticker.Stop()
		for {
			select {
			case <-gCtx.Done():
				return
			case <-ticker.C:
				if err := e.stillHolds(gCtx, conn); err != nil {
					lost <- err
					cancel()
					return
				}
			}
		}
	}()

	_ = g.Wait()
	cancel()
	<-checked

	mu.Lock()
	defer mu.Unlock()
	if failed != nil {
		return &workerError{failed}
	}
	select {
	case err := <-lost:
		log.Warn().Err(err).Msg("Leader election: lock lost, stopped the poller, retry loop and digest scheduler")
		return err
	default:
	}
	return ctx.Err()
}

// stillHolds checks on the server that this connection still holds the lock.
func (e *Elector) stillHolds(ctx context.Context, conn *pgx.Conn) error {
	var held bool
	err := conn.QueryRow(e.bound(ctx), `
		SELECT EXISTS (
			SELECT 1 FROM pg_locks
			WHERE locktype = 'advisory' AND granted AND pid = pg_backend_pid()
			  AND objsubid = 1
			  AND classid = (($1::bigint >> 32) & 4294967295)::bigint::oid
			  AND objid = ($1::bigint & 4294967295)::bigint::oid
		)`, LockKey).Scan(&held)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fmt.Errorf("check advisory lock: %w", err)
	}
	if !held {
		return errors.New("the advisory lock is no longer held by this connection")
	}
	return nil
}

// bound limits one election query to an interval, so a connection that has
// silently died is noticed instead of waited on.
func (e *Elector) bound(ctx context.Context) context.Context {
	bounded, cancel := context.WithTimeout(ctx, e.interval)
	context.AfterFunc(bounded, cancel)
	return bounded
}

// release gives the lock back and closes the connection, even when the
// caller's context has already ended. Closing the connection alone would
// release the lock too; the explicit unlock makes the hand-over immediate.
func release(conn *pgx.Conn) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	_, _ = conn.Exec(ctx, "SELECT pg_advisory_unlock_all()")
	_ = conn.Close(ctx)
}
