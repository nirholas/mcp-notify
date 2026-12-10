package main

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nirholas/mcp-notify/internal/config"
)

// registryBody has the shape of the live MCP Registry list response.
const registryBody = `{
  "servers": [
    {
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
    }
  ],
  "metadata": {"count": 1}
}`

func registryServer(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v0/servers" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(registryBody))
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestFetchServersFromRegistryReadsRegistryEnvelope(t *testing.T) {
	srv := registryServer(t)
	cliConfig = &config.CLIConfig{RegistryURL: srv.URL}
	t.Cleanup(func() { cliConfig = nil })

	servers, err := fetchServersFromRegistry()
	require.NoError(t, err)

	require.Len(t, servers, 1)
	assert.Equal(t, "io.example/weather", servers[0].Name)
	assert.Equal(t, "Forecasts for any city.", servers[0].Description)
	assert.Equal(t, "1.1.0", getServerVersion(servers[0]))
	assert.False(t, servers[0].UpdatedAt.IsZero())
}

func TestLoadConfigHonoursConfigFlag(t *testing.T) {
	path := filepath.Join(t.TempDir(), "custom.yaml")
	require.NoError(t, os.WriteFile(path, []byte("registry_url: http://127.0.0.1:9\ndefault_output: json\n"), 0o600))

	cfgFile = path
	t.Cleanup(func() { cfgFile = "" })

	cfg, err := loadCLIConfig()
	require.NoError(t, err)
	assert.Equal(t, "http://127.0.0.1:9", cfg.RegistryURL)
	assert.Equal(t, "json", cfg.DefaultOutput)
}

func TestSearchServersUsesRegistrySideSearch(t *testing.T) {
	var gotSearch string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotSearch = r.URL.Query().Get("search")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(registryBody))
	}))
	t.Cleanup(srv.Close)
	cliConfig = &config.CLIConfig{RegistryURL: srv.URL}
	t.Cleanup(func() { cliConfig = nil })

	servers, err := searchRegistry("weather", 10)
	require.NoError(t, err)

	assert.Equal(t, "weather", gotSearch, "the registry does the matching instead of the CLI downloading everything")
	require.Len(t, servers, 1)
	assert.Equal(t, "io.example/weather", servers[0].Name)
}

func TestChangesRequestEscapesFilters(t *testing.T) {
	var got url.Values
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.URL.Query()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"changes":[],"total_count":0}`))
	}))
	t.Cleanup(srv.Close)
	cliConfig = &config.CLIConfig{APIEndpoint: srv.URL}
	t.Cleanup(func() { cliConfig = nil })

	_, err := fetchChangesFromAPI(time.Now().Add(-time.Hour), "io.x&limit=1", []string{"a b", "c&d"}, 7)
	require.NoError(t, err)

	assert.Equal(t, "io.x&limit=1", got.Get("namespace"), "a namespace containing & stays one value")
	assert.Equal(t, "a b,c&d", got.Get("keywords"))
	assert.Equal(t, "7", got.Get("limit"))
}

func TestAPIErrorShowsTheMessageAndTheDaemonsExplanation(t *testing.T) {
	body := []byte(`{"error":"Channel type not enabled","details":{"info":"email notifications are disabled on this server: set notifications.email.enabled (environment variable MCP_WATCH_NOTIFICATIONS_EMAIL_ENABLED) to true"}}`)

	err := apiError("400 Bad Request", body)

	require.Error(t, err)
	assert.Contains(t, err.Error(), "400 Bad Request")
	assert.Contains(t, err.Error(), "Channel type not enabled")
	assert.Contains(t, err.Error(), "notifications.email.enabled")
	assert.NotContains(t, err.Error(), `{"error"`, "the JSON envelope is not shown to the user")
}

func TestAPIErrorKeepsABodyThatIsNotTheDaemonsEnvelope(t *testing.T) {
	err := apiError("502 Bad Gateway", []byte("upstream unavailable"))

	require.Error(t, err)
	assert.Contains(t, err.Error(), "502 Bad Gateway")
	assert.Contains(t, err.Error(), "upstream unavailable")
}
