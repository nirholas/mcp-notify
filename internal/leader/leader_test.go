package leader

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nirholas/mcp-notify/test/helpers"
)

const testInterval = 50 * time.Millisecond

// term counts how many times a worker was started and stopped.
type term struct {
	started atomic.Int32
	stopped atomic.Int32
}

// work is a worker that runs until its context ends, as the poller does.
func (c *term) work(ctx context.Context) error {
	c.started.Add(1)
	<-ctx.Done()
	c.stopped.Add(1)
	return ctx.Err()
}

func start(t *testing.T, url string, workers ...func(context.Context) error) (*Elector, context.CancelFunc, <-chan error) {
	t.Helper()
	e := New(Config{URL: url, Interval: testInterval})
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- e.Run(ctx, workers...)
		close(done)
	}()
	t.Cleanup(func() {
		cancel()
		select {
		case <-done:
		case <-time.After(10 * time.Second):
			t.Error("elector did not stop after its context ended")
		}
	})
	return e, cancel, done
}

func lockIsFree(t *testing.T, url string) bool {
	t.Helper()
	ctx := context.Background()
	conn, err := pgx.Connect(ctx, url)
	require.NoError(t, err)
	defer conn.Close(ctx)
	var got bool
	require.NoError(t, conn.QueryRow(ctx, "SELECT pg_try_advisory_lock($1)", LockKey).Scan(&got))
	return got
}

func TestOnlyOneElectorRunsTheWork(t *testing.T) {
	url := helpers.NewDatabaseURL(t)
	var a, b term
	ea, _, _ := start(t, url, a.work)
	eb, _, _ := start(t, url, b.work)

	require.Eventually(t, func() bool { return a.started.Load()+b.started.Load() > 0 }, 10*time.Second, 20*time.Millisecond)
	// Give the standby many chances to take the lock it must not get.
	time.Sleep(10 * testInterval)

	assert.EqualValues(t, 1, a.started.Load()+b.started.Load(), "exactly one replica runs the work")
	assert.NotEqual(t, ea.IsLeader(), eb.IsLeader(), "exactly one elector reports itself leader")
}

func TestStandbyTakesOverWhenTheLeaderStops(t *testing.T) {
	url := helpers.NewDatabaseURL(t)
	var a, b term
	ea, stopA, doneA := start(t, url, a.work)
	require.Eventually(t, func() bool { return a.started.Load() == 1 }, 10*time.Second, 20*time.Millisecond)
	_, _, _ = start(t, url, b.work)
	time.Sleep(4 * testInterval)
	require.EqualValues(t, 0, b.started.Load(), "the standby waits while the leader holds the lock")

	stopA()
	select {
	case err := <-doneA:
		assert.ErrorIs(t, err, context.Canceled)
	case <-time.After(10 * time.Second):
		t.Fatal("the leader did not stop")
	}
	assert.EqualValues(t, 1, a.stopped.Load(), "the leader's work was stopped")
	assert.False(t, ea.IsLeader())

	require.Eventually(t, func() bool { return b.started.Load() == 1 }, 10*time.Second, 20*time.Millisecond, "the standby takes over")
	assert.EqualValues(t, 1, a.started.Load(), "the stopped replica does not run again")
}

func TestStoppingReleasesTheLock(t *testing.T) {
	url := helpers.NewDatabaseURL(t)
	var a term
	_, stop, done := start(t, url, a.work)
	require.Eventually(t, func() bool { return a.started.Load() == 1 }, 10*time.Second, 20*time.Millisecond)
	assert.False(t, lockIsFree(t, url), "the lock is held while the leader runs")

	stop()
	<-done
	assert.True(t, lockIsFree(t, url), "the lock is free once the leader has stopped")
}

func TestLeaderReacquiresAfterItsConnectionIsLost(t *testing.T) {
	url := helpers.NewDatabaseURL(t)
	var a term
	e, _, _ := start(t, url, a.work)
	require.Eventually(t, func() bool { return e.IsLeader() }, 10*time.Second, 20*time.Millisecond)

	ctx := context.Background()
	admin, err := pgx.Connect(ctx, url)
	require.NoError(t, err)
	defer admin.Close(ctx)
	var killed int
	require.NoError(t, admin.QueryRow(ctx,
		`SELECT count(*) FROM (SELECT pg_terminate_backend(pid) FROM pg_stat_activity
		 WHERE application_name = $1 AND datname = current_database()) AS t`, ApplicationName).Scan(&killed))
	require.Equal(t, 1, killed, "the leader holds exactly one dedicated connection")

	require.Eventually(t, func() bool { return a.stopped.Load() == 1 }, 10*time.Second, 20*time.Millisecond,
		"work stops when the lock is gone, so two replicas never lead at once")
	require.Eventually(t, func() bool { return a.started.Load() == 2 && e.IsLeader() }, 10*time.Second, 20*time.Millisecond,
		"the same replica gets the lock back on a new connection")
}

func TestAWorkerFailureStopsTheTermAndReleasesTheLock(t *testing.T) {
	url := helpers.NewDatabaseURL(t)
	boom := errors.New("boom")
	var other term
	_, _, done := start(t, url, func(ctx context.Context) error { return boom }, other.work)

	select {
	case err := <-done:
		assert.ErrorIs(t, err, boom)
	case <-time.After(10 * time.Second):
		t.Fatal("a failing worker should stop the elector")
	}
	assert.EqualValues(t, other.started.Load(), other.stopped.Load(), "the other workers are stopped too")
	assert.True(t, lockIsFree(t, url))
}

func TestElectorReturnsWhenItsContextEndsBeforeItEverLeads(t *testing.T) {
	url := helpers.NewDatabaseURL(t)
	ctx := context.Background()
	holder, err := pgx.Connect(ctx, url)
	require.NoError(t, err)
	defer holder.Close(ctx)
	var got bool
	require.NoError(t, holder.QueryRow(ctx, "SELECT pg_try_advisory_lock($1)", LockKey).Scan(&got))
	require.True(t, got)

	var a term
	_, stop, done := start(t, url, a.work)
	time.Sleep(4 * testInterval)
	stop()
	select {
	case err := <-done:
		assert.ErrorIs(t, err, context.Canceled)
	case <-time.After(10 * time.Second):
		t.Fatal("a standby must stop when asked to")
	}
	assert.EqualValues(t, 0, a.started.Load())
}

func TestUnreachableDatabaseIsRetriedNotFatal(t *testing.T) {
	e := New(Config{URL: "postgres://nobody:none@127.0.0.1:1/none?sslmode=disable&connect_timeout=1", Interval: testInterval})
	ctx, cancel := context.WithTimeout(context.Background(), 600*time.Millisecond)
	defer cancel()
	err := e.Run(ctx, func(context.Context) error { t.Error("work must not run without the lock"); return nil })
	assert.ErrorIs(t, err, context.DeadlineExceeded)
}
