package main

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nirholas/mcp-notify/internal/config"
	"github.com/nirholas/mcp-notify/test/helpers"
)

func TestMain(m *testing.M) {
	code := m.Run()
	helpers.StopShared()
	os.Exit(code)
}

// freePort returns a TCP port nothing is listening on.
func freePort(t *testing.T) int {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port
}

// daemonConfig builds the configuration of a daemon that talks to a fresh
// database, a stand-in registry and the given API port.
func daemonConfig(t *testing.T, apiPort int) *config.Config {
	t.Helper()
	t.Setenv("DATABASE_URL", helpers.NewDatabaseURL(t))
	t.Setenv("MCP_WATCH_REGISTRY_URL", helpers.StartRegistry(t, nil))
	t.Setenv("MCP_WATCH_SERVER_HOST", "127.0.0.1")
	t.Setenv("MCP_WATCH_SERVER_PORT", fmt.Sprint(apiPort))
	t.Setenv("MCP_WATCH_TELEMETRY_METRICS_ENABLED", "false")
	cfg, err := config.Load()
	require.NoError(t, err)
	return cfg
}

// waitForAPI blocks until the daemon answers on its health endpoint.
func waitForAPI(t *testing.T, port int, exited <-chan error) {
	t.Helper()
	url := fmt.Sprintf("http://127.0.0.1:%d/health", port)
	require.Eventually(t, func() bool {
		select {
		case err := <-exited:
			t.Fatalf("the daemon stopped before it served: %v", err)
		default:
		}
		resp, err := http.Get(url)
		if err != nil {
			return false
		}
		resp.Body.Close()
		return resp.StatusCode == http.StatusOK
	}, 60*time.Second, 100*time.Millisecond, "the daemon never served its health endpoint")
}

// A requested shutdown (SIGTERM cancels the root context) is how every
// rollout on Kubernetes and Cloud Run ends a daemon. It must read as a clean
// stop, not as a crash.
func TestRunStopsCleanlyWhenShutdownIsRequested(t *testing.T) {
	port := freePort(t)
	cfg := daemonConfig(t, port)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	exited := make(chan error, 1)
	go func() { exited <- run(ctx, cfg) }()
	waitForAPI(t, port, exited)

	cancel()
	select {
	case err := <-exited:
		assert.NoError(t, err, "a requested shutdown must not be reported as an error")
	case <-time.After(30 * time.Second):
		t.Fatal("the daemon did not stop after shutdown was requested")
	}
}

// A component that fails on its own is still a failure and must still end the
// process with an error.
func TestRunReportsAComponentThatFailsOnItsOwn(t *testing.T) {
	taken, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	defer taken.Close()
	cfg := daemonConfig(t, taken.Addr().(*net.TCPAddr).Port)

	exited := make(chan error, 1)
	go func() { exited <- run(context.Background(), cfg) }()

	select {
	case err := <-exited:
		require.Error(t, err, "an API server that cannot bind its port is a failure")
		assert.Contains(t, err.Error(), "component error")
		assert.NotErrorIs(t, err, context.Canceled, "the real cause must not be masked by the shutdown it triggered")
	case <-time.After(30 * time.Second):
		t.Fatal("the daemon kept running with a component that failed")
	}
}

func TestComponentsResult(t *testing.T) {
	live := context.Background()
	requested, stop := context.WithCancel(context.Background())
	stop()

	cases := []struct {
		name    string
		ctx     context.Context
		err     error
		wantErr bool
	}{
		{"every component finished", live, nil, false},
		{"shutdown requested, components cancelled", requested, context.Canceled, false},
		{"shutdown requested, wrapped cancellation", requested, fmt.Errorf("poller: %w", context.Canceled), false},
		{"shutdown requested, server closed", requested, http.ErrServerClosed, false},
		{"shutdown requested, graceful stop timed out", requested, context.DeadlineExceeded, true},
		{"shutdown requested, a component failed", requested, assert.AnError, true},
		{"no shutdown, a component failed", live, assert.AnError, true},
		{"no shutdown, a component gave up with a cancellation", live, context.Canceled, true},
		{"no shutdown, a server closed itself", live, http.ErrServerClosed, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := componentsResult(tc.ctx, tc.err)
			if tc.wantErr {
				require.Error(t, err)
				assert.ErrorIs(t, err, tc.err, "the cause must stay visible")
				return
			}
			assert.NoError(t, err)
		})
	}
}
