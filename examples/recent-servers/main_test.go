package main

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nirholas/mcp-notify/internal/config"
	"github.com/nirholas/mcp-notify/internal/registry"
)

const body = `{
  "servers": [
    {"server": {"name": "io.example/old-tool", "description": "Files.", "version": "2.0.0"},
     "_meta": {"io.modelcontextprotocol.registry/official": {"status": "active",
       "publishedAt": "2026-01-01T00:00:00Z", "updatedAt": "2026-12-08T05:00:00Z", "isLatest": true}}},
    {"server": {"name": "io.example/weather", "description": "Forecasts for any city.", "version": "0.1.0"},
     "_meta": {"io.modelcontextprotocol.registry/official": {"status": "active",
       "publishedAt": "2026-12-08T06:00:00Z", "updatedAt": "2026-12-08T06:00:00Z", "isLatest": true}}}
  ],
  "metadata": {"count": 2}
}`

func newClient(t *testing.T, seenQuery *string) *registry.Client {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*seenQuery = r.URL.RawQuery
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return registry.NewClient(config.RegistryConfig{URL: srv.URL, Timeout: 5 * time.Second, UserAgent: "test"})
}

func TestRunListsNewestFirstAndLabelsNewServers(t *testing.T) {
	var query string
	client := newClient(t, &query)
	since := time.Date(2026, 12, 8, 4, 0, 0, 0, time.UTC)

	var out bytes.Buffer
	require.NoError(t, run(context.Background(), &out, client, since, "", 10))

	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	require.Len(t, lines, 2)
	assert.True(t, strings.HasPrefix(lines[0], "new"), lines[0])
	assert.Contains(t, lines[0], "io.example/weather")
	assert.True(t, strings.HasPrefix(lines[1], "updated"), lines[1])
	assert.Contains(t, lines[1], "io.example/old-tool")
	assert.Contains(t, query, "updated_since=2026-12-08T04%3A00%3A00Z")
}

func TestRunFiltersByKeywordAndExplainsAnEmptyResult(t *testing.T) {
	var query string
	client := newClient(t, &query)
	since := time.Date(2026, 12, 8, 4, 0, 0, 0, time.UTC)

	var out bytes.Buffer
	require.NoError(t, run(context.Background(), &out, client, since, "forecasts", 10))
	assert.Contains(t, out.String(), "io.example/weather")
	assert.NotContains(t, out.String(), "old-tool")

	out.Reset()
	require.NoError(t, run(context.Background(), &out, client, since, "no-such-thing", 10))
	assert.Contains(t, out.String(), "No matching servers changed since 2026-12-08T04:00:00Z.")
}
