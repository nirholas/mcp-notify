package registry

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nirholas/mcp-notify/internal/config"
)

// page1 and page2 use the response shape of the live MCP Registry
// (https://registry.modelcontextprotocol.io/v0/servers): every entry wraps the
// server document in "server" and carries registry metadata under "_meta".
const page1 = `{
  "servers": [
    {
      "server": {
        "$schema": "https://static.modelcontextprotocol.io/schemas/2025-12-11/server.schema.json",
        "name": "io.example/weather",
        "description": "Forecasts for any city.",
        "version": "1.1.0",
        "repository": {"url": "https://github.com/example/weather", "source": "github"},
        "packages": [{"registryType": "npm", "identifier": "@example/weather", "version": "1.1.0"}],
        "remotes": [{"type": "streamable-http", "url": "https://example.com/mcp"}]
      },
      "_meta": {"io.modelcontextprotocol.registry/official": {
        "status": "active",
        "publishedAt": "2026-11-26T09:35:04.346359Z",
        "updatedAt": "2026-11-30T02:53:33.592743Z",
        "isLatest": true
      }}
    },
    {
      "server": {"name": "io.example/retired", "description": "Gone.", "version": "0.1.0"},
      "_meta": {"io.modelcontextprotocol.registry/official": {
        "status": "deleted",
        "publishedAt": "2026-01-01T00:00:00Z",
        "updatedAt": "2026-02-01T00:00:00Z",
        "isLatest": true
      }}
    }
  ],
  "metadata": {"nextCursor": "io.example/weather:1.1.0", "count": 2}
}`

const page2 = `{
  "servers": [
    {
      "server": {"name": "io.example/notes", "description": "Notes.", "version": "2.0.0"},
      "_meta": {"io.modelcontextprotocol.registry/official": {
        "status": "active",
        "publishedAt": "2026-12-01T00:00:00Z",
        "updatedAt": "2026-12-02T00:00:00Z",
        "isLatest": true
      }}
    }
  ],
  "metadata": {"count": 1}
}`

type recordedRequest struct {
	path  string
	query map[string][]string
}

func newRegistryServer(t *testing.T) (*Client, *[]recordedRequest) {
	t.Helper()

	var mu sync.Mutex
	var seen []recordedRequest

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		seen = append(seen, recordedRequest{path: r.URL.EscapedPath(), query: r.URL.Query()})
		mu.Unlock()

		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.EscapedPath() == "/v0/servers" && r.URL.Query().Get("search") == "notes":
			_, _ = w.Write([]byte(page2))
		case r.URL.EscapedPath() == "/v0/servers" && r.URL.Query().Get("cursor") == "":
			_, _ = w.Write([]byte(page1))
		case r.URL.EscapedPath() == "/v0/servers" && r.URL.Query().Get("cursor") != "":
			_, _ = w.Write([]byte(page2))
		case r.URL.EscapedPath() == "/v0/servers/io.example%2Fweather/versions/latest":
			_, _ = w.Write([]byte(singleWeather))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)

	return NewClient(config.RegistryConfig{
		URL:           srv.URL,
		Timeout:       5 * time.Second,
		RetryAttempts: 0,
		UserAgent:     "mcp-notify-test",
	}), &seen
}

const singleWeather = `{
  "server": {
    "name": "io.example/weather",
    "description": "Forecasts for any city.",
    "version": "1.1.0",
    "remotes": [{"type": "streamable-http", "url": "https://example.com/mcp"}]
  },
  "_meta": {"io.modelcontextprotocol.registry/official": {
    "status": "active",
    "publishedAt": "2026-11-26T09:35:04Z",
    "updatedAt": "2026-11-30T02:53:33Z",
    "isLatest": true
  }}
}`

func TestListServersDecodesRegistryEnvelope(t *testing.T) {
	client, _ := newRegistryServer(t)

	servers, err := client.ListServers(context.Background())
	require.NoError(t, err)

	require.Len(t, servers, 2, "deleted servers are dropped, both pages are read")
	assert.Equal(t, "io.example/weather", servers[0].Name)
	assert.Equal(t, "Forecasts for any city.", servers[0].Description)
	require.NotNil(t, servers[0].VersionDetail)
	assert.Equal(t, "1.1.0", servers[0].VersionDetail.Version)
	assert.True(t, servers[0].VersionDetail.IsLatest)
	assert.Equal(t, time.Date(2026, 11, 30, 2, 53, 33, 592743000, time.UTC), servers[0].UpdatedAt)
	require.Len(t, servers[0].Packages, 1)
	assert.Equal(t, "@example/weather", servers[0].Packages[0].Name)
	require.Len(t, servers[0].Remotes, 1)
	assert.Equal(t, "streamable-http", servers[0].Remotes[0].TransportType)
	assert.Equal(t, "https://example.com/mcp", servers[0].Remotes[0].URL)
	assert.Equal(t, "io.example/notes", servers[1].Name)
}

func TestListServersAsksForLatestVersionsOnly(t *testing.T) {
	client, seen := newRegistryServer(t)

	_, err := client.ListServers(context.Background())
	require.NoError(t, err)

	require.NotEmpty(t, *seen)
	for _, req := range *seen {
		assert.Equal(t, []string{"latest"}, req.query["version"], "one entry per server, not one per published version")
	}
}

func TestGetServerUsesLatestVersionEndpoint(t *testing.T) {
	client, _ := newRegistryServer(t)

	server, err := client.GetServer(context.Background(), "io.example/weather")
	require.NoError(t, err)
	require.NotNil(t, server)
	assert.Equal(t, "io.example/weather", server.Name)
	assert.Equal(t, "Forecasts for any city.", server.Description)
	require.NotNil(t, server.VersionDetail)
	assert.Equal(t, "1.1.0", server.VersionDetail.Version)

	missing, err := client.GetServer(context.Background(), "io.example/missing")
	require.NoError(t, err)
	assert.Nil(t, missing, "an unknown server is reported as nil, not an error")
}

func TestGetServersUpdatedSinceDecodesRegistryEnvelope(t *testing.T) {
	client, seen := newRegistryServer(t)

	servers, err := client.GetServersUpdatedSince(context.Background(), time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC))
	require.NoError(t, err)

	require.Len(t, servers, 2)
	assert.Equal(t, "io.example/weather", servers[0].Name)
	assert.Equal(t, "io.example/notes", servers[1].Name)
	require.NotEmpty(t, *seen)
	assert.Equal(t, []string{"2026-11-01T00:00:00Z"}, (*seen)[0].query["updated_since"])
}

func TestListServersUpToStopsAfterEnoughServers(t *testing.T) {
	client, seen := newRegistryServer(t)

	servers, err := client.ListServersUpTo(context.Background(), 1)
	require.NoError(t, err)

	require.Len(t, servers, 1)
	assert.Equal(t, "io.example/weather", servers[0].Name)
	assert.Len(t, *seen, 1, "the second page is never requested")
	assert.Equal(t, []string{"1"}, (*seen)[0].query["limit"], "the page size shrinks to the number wanted")
}

func TestSearchServersAsksTheRegistryToMatchNames(t *testing.T) {
	client, seen := newRegistryServer(t)

	servers, err := client.SearchServers(context.Background(), "notes", 10)
	require.NoError(t, err)

	require.Len(t, servers, 1)
	assert.Equal(t, "io.example/notes", servers[0].Name)
	require.Len(t, *seen, 1)
	assert.Equal(t, []string{"notes"}, (*seen)[0].query["search"])
	assert.Equal(t, []string{"latest"}, (*seen)[0].query["version"])
}

// The live registry answers GET /v0/health with 200 and has no /health route
// (verified against https://registry.modelcontextprotocol.io on 2026-12-10), so
// the probe has to ask for the former.
func TestHealthCheckAsksTheRegistryForV0Health(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v0/health" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	}))
	t.Cleanup(srv.Close)
	client := NewClient(config.RegistryConfig{URL: srv.URL, Timeout: 5 * time.Second, UserAgent: "mcp-notify-test"})

	assert.NoError(t, client.HealthCheck(context.Background()))
}

func TestHealthCheckFailsWhenTheRegistryIsDown(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "down", http.StatusServiceUnavailable)
	}))
	t.Cleanup(srv.Close)
	client := NewClient(config.RegistryConfig{URL: srv.URL, Timeout: 5 * time.Second, UserAgent: "mcp-notify-test"})

	assert.Error(t, client.HealthCheck(context.Background()))
}
