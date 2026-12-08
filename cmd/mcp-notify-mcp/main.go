// Package main provides an MCP server for querying the MCP Registry.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/nirholas/mcp-notify/internal/config"
	"github.com/nirholas/mcp-notify/internal/registry"
)

// Tool argument types
type SearchServersArgs struct {
	Query string `json:"query" jsonschema:"Text to look for in server names"`
	Limit int    `json:"limit,omitempty" jsonschema:"Maximum number of results (default 20)"`
}

type GetServerArgs struct {
	Name string `json:"name" jsonschema:"The exact name of the MCP server to get details for"`
}

type ListCategoriesArgs struct{}

type ListByTagArgs struct {
	Tag   string `json:"tag" jsonschema:"Tag to filter servers by (e.g. database, ai, productivity)"`
	Limit int    `json:"limit,omitempty" jsonschema:"Maximum number of results (default 20)"`
}

type GetStatsArgs struct{}

var client *registry.Client

// newServer builds the MCP server with its four registry tools.
func newServer() *mcp.Server {
	server := mcp.NewServer(&mcp.Implementation{
		Name:    "mcp-notify",
		Version: "1.0.0",
	}, nil)

	mcp.AddTool(server, &mcp.Tool{
		Name:        "search_servers",
		Description: "Search the MCP Registry for servers whose name contains the query (for example weather or filesystem). Use this to discover MCP servers that provide specific capabilities.",
	}, searchServers)

	mcp.AddTool(server, &mcp.Tool{
		Name:        "get_server",
		Description: "Get detailed information about a specific MCP server by its exact name, including description, version, repository, and capabilities.",
	}, getServer)

	mcp.AddTool(server, &mcp.Tool{
		Name:        "list_servers",
		Description: "List MCP servers from the registry with basic information.",
	}, listServers)

	mcp.AddTool(server, &mcp.Tool{
		Name:        "get_stats",
		Description: "Get statistics about the MCP Registry, including total server count and recent activity.",
	}, getStats)

	return server
}

// defaultRegistryURL is the official MCP Registry.
const defaultRegistryURL = "https://registry.modelcontextprotocol.io"

// registryConfig returns the registry client settings: the config file when it
// loads, MCP_WATCH_REGISTRY_URL when set, and the official registry otherwise.
// The environment variable works even when the full daemon config (which needs
// a database) does not load.
func registryConfig() config.RegistryConfig {
	cfg := config.RegistryConfig{}
	if loaded, err := config.Load(); err == nil {
		cfg = loaded.Registry
	}
	if override := os.Getenv("MCP_WATCH_REGISTRY_URL"); override != "" {
		cfg.URL = override
	}
	if cfg.URL == "" {
		cfg.URL = defaultRegistryURL
	}
	if cfg.Timeout <= 0 {
		cfg.Timeout = 30 * time.Second
	}
	if cfg.RetryAttempts <= 0 {
		cfg.RetryAttempts = 2
	}
	if cfg.RetryDelay <= 0 {
		cfg.RetryDelay = time.Second
	}
	if cfg.UserAgent == "" {
		cfg.UserAgent = "mcp-notify-mcp"
	}
	return cfg
}

func main() {
	client = registry.NewClient(registryConfig())

	// Run the server on stdio
	if err := newServer().Run(context.Background(), &mcp.StdioTransport{}); err != nil {
		log.Fatalf("Server failed: %v", err)
	}
}

func searchServers(ctx context.Context, req *mcp.CallToolRequest, args SearchServersArgs) (*mcp.CallToolResult, any, error) {
	if args.Query == "" {
		return &mcp.CallToolResult{
			Content: []mcp.Content{
				&mcp.TextContent{Text: "Please provide a search query"},
			},
			IsError: true,
		}, nil, nil
	}

	limit := args.Limit
	if limit <= 0 {
		limit = 20
	}

	matches, err := client.SearchServers(ctx, args.Query, limit)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to search servers: %w", err)
	}

	if len(matches) == 0 {
		return &mcp.CallToolResult{
			Content: []mcp.Content{
				&mcp.TextContent{Text: fmt.Sprintf("No servers found matching '%s'", args.Query)},
			},
		}, nil, nil
	}

	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("Found %d servers matching '%s':\n\n", len(matches), args.Query))
	for _, s := range matches {
		sb.WriteString(fmt.Sprintf("**%s**\n", s.Name))
		if s.Description != "" {
			sb.WriteString(fmt.Sprintf("  %s\n", truncate(s.Description, 100)))
		}
		if s.Repository != nil && s.Repository.URL != "" {
			sb.WriteString(fmt.Sprintf("  Repository: %s\n", s.Repository.URL))
		}
		sb.WriteString("\n")
	}

	return &mcp.CallToolResult{
		Content: []mcp.Content{
			&mcp.TextContent{Text: sb.String()},
		},
	}, nil, nil
}

func getServer(ctx context.Context, req *mcp.CallToolRequest, args GetServerArgs) (*mcp.CallToolResult, any, error) {
	if args.Name == "" {
		return &mcp.CallToolResult{
			Content: []mcp.Content{
				&mcp.TextContent{Text: "Please provide a server name"},
			},
			IsError: true,
		}, nil, nil
	}

	found, err := client.GetServer(ctx, args.Name)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to fetch server: %w", err)
	}

	if found == nil {
		return &mcp.CallToolResult{
			Content: []mcp.Content{
				&mcp.TextContent{Text: fmt.Sprintf("Server '%s' not found in the registry", args.Name)},
			},
		}, nil, nil
	}

	// Format detailed output
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("# %s\n\n", found.Name))
	if found.Description != "" {
		sb.WriteString(fmt.Sprintf("%s\n\n", found.Description))
	}
	if found.VersionDetail != nil && found.VersionDetail.Version != "" {
		sb.WriteString(fmt.Sprintf("**Version:** %s\n", found.VersionDetail.Version))
	}
	if found.Repository != nil && found.Repository.URL != "" {
		sb.WriteString(fmt.Sprintf("**Repository:** %s\n", found.Repository.URL))
		if found.Repository.Source != "" {
			sb.WriteString(fmt.Sprintf("**Source:** %s\n", found.Repository.Source))
		}
	}

	return &mcp.CallToolResult{
		Content: []mcp.Content{
			&mcp.TextContent{Text: sb.String()},
		},
	}, nil, nil
}

type ListServersArgs struct {
	Limit int `json:"limit,omitempty" jsonschema:"Maximum number of results (default 50)"`
}

func listServers(ctx context.Context, req *mcp.CallToolRequest, args ListServersArgs) (*mcp.CallToolResult, any, error) {
	limit := args.Limit
	if limit <= 0 {
		limit = 50
	}

	servers, err := client.ListServersUpTo(ctx, limit)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to fetch servers: %w", err)
	}

	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("MCP Registry - showing %d servers:\n\n", len(servers)))

	for _, s := range servers {
		if s.Description != "" {
			sb.WriteString(fmt.Sprintf("- **%s**: %s\n", s.Name, truncate(s.Description, 80)))
		} else {
			sb.WriteString(fmt.Sprintf("- **%s**\n", s.Name))
		}
	}

	return &mcp.CallToolResult{
		Content: []mcp.Content{
			&mcp.TextContent{Text: sb.String()},
		},
	}, nil, nil
}

func getStats(ctx context.Context, req *mcp.CallToolRequest, args GetStatsArgs) (*mcp.CallToolResult, any, error) {
	servers, err := client.ListServers(ctx)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to fetch servers: %w", err)
	}

	// Count servers with various attributes
	withDesc := 0
	withRepo := 0
	withVersion := 0
	for _, s := range servers {
		if s.Description != "" {
			withDesc++
		}
		if s.Repository != nil && s.Repository.URL != "" {
			withRepo++
		}
		if s.VersionDetail != nil && s.VersionDetail.Version != "" {
			withVersion++
		}
	}

	stats := map[string]any{
		"total_servers":    len(servers),
		"with_description": withDesc,
		"with_repository":  withRepo,
		"with_version":     withVersion,
		"registry_url":     client.BaseURL(),
		"last_checked":     time.Now().UTC().Format(time.RFC3339),
	}

	jsonData, _ := json.MarshalIndent(stats, "", "  ")

	return &mcp.CallToolResult{
		Content: []mcp.Content{
			&mcp.TextContent{Text: string(jsonData)},
		},
	}, nil, nil
}

func truncate(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen-3] + "..."
}
