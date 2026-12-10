package poller

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nirholas/mcp-notify/internal/config"
	"github.com/nirholas/mcp-notify/internal/leader"
	"github.com/nirholas/mcp-notify/internal/notifier"
	"github.com/nirholas/mcp-notify/internal/registry"
	"github.com/nirholas/mcp-notify/pkg/types"
	"github.com/nirholas/mcp-notify/test/helpers"
)

var (
	alpha = helpers.RegistryServer{Name: "io.example/alpha", Description: "Alpha server", Version: "1.0.0"}
	beta  = helpers.RegistryServer{Name: "io.example/beta", Description: "Beta server", Version: "1.0.0"}
)

// countingRegistry serves the registry stub and counts how often it is asked
// for the server list, which is one request per poll cycle.
func countingRegistry(t *testing.T, servers ...helpers.RegistryServer) (string, *atomic.Int32) {
	t.Helper()
	target, err := url.Parse(helpers.StartRegistry(t, servers))
	require.NoError(t, err)
	proxy := httputil.NewSingleHostReverseProxy(target)
	var lists atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v0/servers" {
			lists.Add(1)
		}
		proxy.ServeHTTP(w, r)
	}))
	t.Cleanup(srv.Close)
	return srv.URL, &lists
}

func newPoller(t *testing.T, env *helpers.APIEnv, registryURL string) *Poller {
	t.Helper()
	dispatcher, err := notifier.NewDispatcher(config.NotificationsConfig{}, env.DB)
	require.NoError(t, err)
	return New(Config{
		Client: registry.NewClient(config.RegistryConfig{
			URL: registryURL, Timeout: 5 * time.Second, UserAgent: "mcp-notify-test",
		}),
		Database:        env.DB,
		Dispatcher:      dispatcher,
		SubscriptionMgr: env.Manager,
		PollInterval:    100 * time.Millisecond,
	})
}

func changesRecorded(t *testing.T, env *helpers.APIEnv) []types.Change {
	t.Helper()
	changes, err := env.DB.GetChangesSince(context.Background(), time.Unix(0, 0), 100)
	require.NoError(t, err)
	return changes
}

// Two replicas, one database: only the leader polls the registry, and when it
// stops the other replica takes over.
func TestOnlyTheLeaderPollsAndAStandbyTakesOver(t *testing.T) {
	env := helpers.StartAPIWith(t, helpers.APIOptions{})
	urlA, pollsA := countingRegistry(t, alpha)
	urlB, pollsB := countingRegistry(t, alpha)
	pa, pb := newPoller(t, env, urlA), newPoller(t, env, urlB)

	run := func(p *Poller) (context.CancelFunc, <-chan error) {
		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan error, 1)
		e := leader.New(leader.Config{URL: env.DatabaseURL, Interval: 50 * time.Millisecond})
		go func() { done <- e.Run(ctx, p.Run) }()
		t.Cleanup(cancel)
		return cancel, done
	}
	stopA, doneA := run(pa)
	stopB, doneB := run(pb)

	require.Eventually(t, func() bool { return pollsA.Load()+pollsB.Load() >= 3 }, 15*time.Second, 20*time.Millisecond,
		"the leader polls on every tick")
	assert.True(t, pollsA.Load() == 0 || pollsB.Load() == 0, "a standby never polls: replica A polled %d times, replica B %d", pollsA.Load(), pollsB.Load())

	leaderIsA := pollsA.Load() > 0
	standbyPolls, stopLeader, leaderDone, stopStandby, standbyDone := pollsB, stopA, doneA, stopB, doneB
	if !leaderIsA {
		standbyPolls, stopLeader, leaderDone, stopStandby, standbyDone = pollsA, stopB, doneB, stopA, doneA
	}
	stopLeader()
	select {
	case <-leaderDone:
	case <-time.After(10 * time.Second):
		t.Fatal("the leader did not stop")
	}
	require.Eventually(t, func() bool { return standbyPolls.Load() >= 2 }, 15*time.Second, 20*time.Millisecond,
		"the standby takes over polling once the leader has stopped")

	stopStandby()
	<-standbyDone
}

// A replica that takes over must continue from the snapshot the last leader
// stored, so the changes made in between are announced once and not lost.
func TestLeaderResumesFromTheStoredSnapshot(t *testing.T) {
	env := helpers.StartAPIWith(t, helpers.APIOptions{})
	before := newPoller(t, env, helpers.StartRegistry(t, []helpers.RegistryServer{alpha}))
	require.NoError(t, before.poll(context.Background()))

	successor := newPoller(t, env, helpers.StartRegistry(t, []helpers.RegistryServer{alpha, beta}))
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() { _ = successor.Run(ctx) }()

	require.Eventually(t, func() bool {
		for _, c := range changesRecorded(t, env) {
			if c.ServerName == beta.Name && c.ChangeType == types.ChangeTypeNew {
				return true
			}
		}
		return false
	}, 10*time.Second, 50*time.Millisecond, "the server added while no one polled is reported")
}

// A replica that led before, lost the lock, and leads again holds an old
// snapshot in memory. Another replica has announced the changes since, so
// diffing against the old one would announce them a second time.
func TestLeaderDoesNotAnnounceWhatAnotherLeaderAlreadyDid(t *testing.T) {
	env := helpers.StartAPIWith(t, helpers.APIOptions{})
	registryURL := helpers.StartRegistry(t, []helpers.RegistryServer{alpha, beta})

	p := newPoller(t, env, registryURL)
	stale := newPoller(t, env, helpers.StartRegistry(t, []helpers.RegistryServer{alpha}))
	require.NoError(t, stale.poll(context.Background()))
	p.lastSnapshot = stale.GetLastSnapshot()

	// The leader in between saw both servers and stored that snapshot.
	other := newPoller(t, env, registryURL)
	require.NoError(t, other.poll(context.Background()))

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { _ = p.Run(ctx); close(done) }()
	time.Sleep(600 * time.Millisecond)
	cancel()
	<-done

	assert.Empty(t, changesRecorded(t, env), "nothing changed since the last stored snapshot, so nothing is announced")
}
