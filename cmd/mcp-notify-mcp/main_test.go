package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nirholas/mcp-notify/internal/config"
	"github.com/nirholas/mcp-notify/internal/registry"
)

const listBody = `{
  "servers": [
    {
      "server": {
        "name": "io.example/weather",
        "description": "Forecasts for any city.",
        "version": "1.1.0",
        "repository": {"url": "https://github.com/example/weather", "source": "github"}
      },
      "_meta": {"io.modelcontextprotocol.registry/official": {
        "status": "active", "publishedAt": "2026-11-26T09:35:04Z", "updatedAt": "2026-11-30T02:53:33Z", "isLatest": true
      }}
    }
  ],
  "metadata": {"count": 1}
}`

const oneBody = `{
  "server": {
    "name": "io.example/weather",
    "description": "Forecasts for any city.",
    "version": "1.1.0",
    "repository": {"url": "https://github.com/example/weather", "source": "github"}
  },
  "_meta": {"io.modelcontextprotocol.registry/official": {
    "status": "active", "publishedAt": "2026-11-26T09:35:04Z", "updatedAt": "2026-11-30T02:53:33Z", "isLatest": true
  }}
}`

// connect starts the server against a local registry and returns a connected
// MCP client session, exactly as a real MCP client would see it.
func connect(t *testing.T) *mcp.ClientSession {
	t.Helper()

	registrySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.EscapedPath() {
		case "/v0/servers":
			_, _ = w.Write([]byte(listBody))
		case "/v0/servers/io.example%2Fweather/versions/latest":
			_, _ = w.Write([]byte(oneBody))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(registrySrv.Close)

	client = registry.NewClient(config.RegistryConfig{
		URL:       registrySrv.URL,
		Timeout:   5 * time.Second,
		UserAgent: "mcp-notify-test",
	})

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	t.Cleanup(cancel)

	serverTransport, clientTransport := mcp.NewInMemoryTransports()
	serverSession, err := newServer().Connect(ctx, serverTransport, nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = serverSession.Close() })

	session, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0"}, nil).Connect(ctx, clientTransport, nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = session.Close() })
	return session
}

func textOf(t *testing.T, res *mcp.CallToolResult) string {
	t.Helper()
	require.NotEmpty(t, res.Content)
	text, ok := res.Content[0].(*mcp.TextContent)
	require.True(t, ok, "first content block is text")
	return text.Text
}

func TestServerListsItsFourTools(t *testing.T) {
	session := connect(t)

	tools, err := session.ListTools(context.Background(), nil)
	require.NoError(t, err)

	var names []string
	for _, tool := range tools.Tools {
		names = append(names, tool.Name)
		assert.NotNil(t, tool.InputSchema, "%s publishes an input schema", tool.Name)
	}
	assert.ElementsMatch(t, []string{"search_servers", "get_server", "list_servers", "get_stats"}, names)
}

func TestInputSchemasCarryFieldDescriptions(t *testing.T) {
	session := connect(t)

	tools, err := session.ListTools(context.Background(), nil)
	require.NoError(t, err)

	for _, tool := range tools.Tools {
		if tool.Name != "search_servers" {
			continue
		}
		schema, ok := tool.InputSchema.(map[string]any)
		require.True(t, ok)
		props := schema["properties"].(map[string]any)
		query := props["query"].(map[string]any)
		assert.Equal(t, "Text to look for in server names", query["description"])
	}
}

func TestGetServerReturnsRegistryDetails(t *testing.T) {
	session := connect(t)

	res, err := session.CallTool(context.Background(), &mcp.CallToolParams{
		Name:      "get_server",
		Arguments: map[string]any{"name": "io.example/weather"},
	})
	require.NoError(t, err)
	require.False(t, res.IsError)

	text := textOf(t, res)
	assert.Contains(t, text, "# io.example/weather")
	assert.Contains(t, text, "**Version:** 1.1.0")
	assert.Contains(t, text, "https://github.com/example/weather")
}

func TestGetServerReportsUnknownName(t *testing.T) {
	session := connect(t)

	res, err := session.CallTool(context.Background(), &mcp.CallToolParams{
		Name:      "get_server",
		Arguments: map[string]any{"name": "io.example/nope"},
	})
	require.NoError(t, err)
	assert.Contains(t, textOf(t, res), "not found in the registry")
}

func TestListServersShowsRegistryEntries(t *testing.T) {
	session := connect(t)

	res, err := session.CallTool(context.Background(), &mcp.CallToolParams{
		Name:      "list_servers",
		Arguments: map[string]any{"limit": 5},
	})
	require.NoError(t, err)
	assert.Contains(t, textOf(t, res), "**io.example/weather**: Forecasts for any city.")
}

func TestSearchServersReturnsMatches(t *testing.T) {
	session := connect(t)

	res, err := session.CallTool(context.Background(), &mcp.CallToolParams{
		Name:      "search_servers",
		Arguments: map[string]any{"query": "weather"},
	})
	require.NoError(t, err)
	require.False(t, res.IsError)

	text := textOf(t, res)
	assert.Contains(t, text, "Found 1 servers matching 'weather'")
	assert.Contains(t, text, "**io.example/weather**")
}

func TestRegistryConfigDefaultsToOfficialRegistry(t *testing.T) {
	t.Setenv("MCP_WATCH_REGISTRY_URL", "")
	t.Setenv("HOME", t.TempDir())

	cfg := registryConfig()

	assert.Equal(t, "https://registry.modelcontextprotocol.io", cfg.URL)
	assert.Equal(t, 30*time.Second, cfg.Timeout)
	assert.NotEmpty(t, cfg.UserAgent)
}

func TestRegistryConfigHonoursEnvironmentOverride(t *testing.T) {
	t.Setenv("MCP_WATCH_REGISTRY_URL", "http://127.0.0.1:9999")
	t.Setenv("HOME", t.TempDir())

	assert.Equal(t, "http://127.0.0.1:9999", registryConfig().URL)
}
