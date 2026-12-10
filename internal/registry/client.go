// Package registry provides a client for the MCP Registry API.
package registry

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/rs/zerolog/log"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"

	"github.com/nirholas/mcp-notify/internal/config"
	"github.com/nirholas/mcp-notify/pkg/types"
)

var tracer = otel.Tracer("registry-client")

// Client is a client for the MCP Registry API.
type Client struct {
	baseURL       string
	httpClient    *http.Client
	userAgent     string
	retryAttempts int
	retryDelay    time.Duration
}

// NewClient creates a new registry client.
func NewClient(cfg config.RegistryConfig) *Client {
	return &Client{
		baseURL: cfg.URL,
		httpClient: &http.Client{
			Timeout: cfg.Timeout,
		},
		userAgent:     cfg.UserAgent,
		retryAttempts: cfg.RetryAttempts,
		retryDelay:    cfg.RetryDelay,
	}
}

// ListServers fetches all servers from the registry with pagination.
func (c *Client) ListServers(ctx context.Context) ([]types.Server, error) {
	ctx, span := tracer.Start(ctx, "ListServers")
	defer span.End()

	var allServers []types.Server
	var cursor string
	pageCount := 0

	for {
		pageCount++
		span.AddEvent("fetching page", trace.WithAttributes(
			attribute.Int("page", pageCount),
			attribute.String("cursor", cursor),
		))

		servers, nextCursor, err := c.listServersPage(ctx, cursor, 100)
		if err != nil {
			span.RecordError(err)
			return nil, fmt.Errorf("failed to fetch page %d: %w", pageCount, err)
		}

		allServers = append(allServers, servers...)

		if nextCursor == "" {
			break
		}
		cursor = nextCursor

		// Safety limit to prevent infinite loops
		if pageCount > 1000 {
			log.Warn().Msg("Reached maximum page limit")
			break
		}
	}

	span.SetAttributes(attribute.Int("total_servers", len(allServers)))
	log.Debug().Int("server_count", len(allServers)).Int("pages", pageCount).Msg("Fetched all servers")

	return allServers, nil
}

// ListServersUpTo fetches servers page by page and stops as soon as max have
// been collected, so a caller that wants a handful does not download the whole
// registry. A max of zero or less behaves like ListServers.
func (c *Client) ListServersUpTo(ctx context.Context, max int) ([]types.Server, error) {
	if max <= 0 {
		return c.ListServers(ctx)
	}
	return c.collect(ctx, url.Values{}, max)
}

// SearchServers asks the registry for servers whose name contains query, and
// returns at most max of them (all matches when max is zero or less). The
// match is done by the registry, so it is fast but covers names only.
func (c *Client) SearchServers(ctx context.Context, query string, max int) ([]types.Server, error) {
	q := url.Values{}
	q.Set("search", query)
	return c.collect(ctx, q, max)
}

// collect pages through /v0/servers with the given base query until max
// servers are gathered or the registry runs out.
func (c *Client) collect(ctx context.Context, base url.Values, max int) ([]types.Server, error) {
	var collected []types.Server
	var cursor string

	for {
		pageSize := 100
		if max > 0 && max-len(collected) < pageSize {
			pageSize = max - len(collected)
		}

		q := url.Values{}
		for k, v := range base {
			q[k] = v
		}
		q.Set("limit", strconv.Itoa(pageSize))

		servers, nextCursor, err := c.fetchPage(ctx, q, cursor)
		if err != nil {
			return nil, err
		}

		collected = append(collected, servers...)
		if max > 0 && len(collected) >= max {
			return collected[:max], nil
		}
		if nextCursor == "" || nextCursor == cursor {
			return collected, nil
		}
		cursor = nextCursor
	}
}

// registryEntry is one element of the registry's list response and the whole
// body of its single-server response: the server document is wrapped in
// "server" and registry bookkeeping lives under "_meta".
type registryEntry struct {
	Server struct {
		Name        string `json:"name"`
		Description string `json:"description"`
		Repository  *struct {
			URL    string `json:"url"`
			Source string `json:"source"`
		} `json:"repository"`
		Version  string `json:"version"`
		Packages []struct {
			RegistryType string `json:"registryType"`
			Identifier   string `json:"identifier"`
			Name         string `json:"name"`
			Version      string `json:"version"`
		} `json:"packages"`
		Remotes []struct {
			Type string `json:"type"`
			URL  string `json:"url"`
		} `json:"remotes"`
	} `json:"server"`
	Meta struct {
		Official struct {
			Status      string `json:"status"`
			PublishedAt string `json:"publishedAt"`
			UpdatedAt   string `json:"updatedAt"`
			IsLatest    bool   `json:"isLatest"`
		} `json:"io.modelcontextprotocol.registry/official"`
	} `json:"_meta"`
}

// registryStatusDeleted marks a server the registry has withdrawn.
const registryStatusDeleted = "deleted"

// toServer converts a registry entry to the package's Server type.
func (e registryEntry) toServer() types.Server {
	server := types.Server{
		Name:        e.Server.Name,
		Description: e.Server.Description,
	}
	if e.Server.Repository != nil {
		server.Repository = &types.Repository{
			URL:    e.Server.Repository.URL,
			Source: e.Server.Repository.Source,
		}
	}
	if e.Server.Version != "" {
		server.VersionDetail = &types.VersionDetail{
			Version:  e.Server.Version,
			IsLatest: e.Meta.Official.IsLatest,
		}
	}
	if t, err := time.Parse(time.RFC3339, e.Meta.Official.PublishedAt); err == nil {
		server.CreatedAt = t
	}
	if t, err := time.Parse(time.RFC3339, e.Meta.Official.UpdatedAt); err == nil {
		server.UpdatedAt = t
	}
	for _, p := range e.Server.Packages {
		pkg := types.Package{
			RegistryType: p.RegistryType,
			Name:         p.Name,
			Version:      p.Version,
		}
		if pkg.Name == "" {
			pkg.Name = p.Identifier
		}
		server.Packages = append(server.Packages, pkg)
	}
	for _, r := range e.Server.Remotes {
		server.Remotes = append(server.Remotes, types.Remote{
			TransportType: r.Type,
			URL:           r.URL,
		})
	}
	return server
}

// listServersPage fetches a single page of servers.
func (c *Client) listServersPage(ctx context.Context, cursor string, limit int) ([]types.Server, string, error) {
	ctx, span := tracer.Start(ctx, "listServersPage")
	defer span.End()

	q := url.Values{}
	q.Set("limit", strconv.Itoa(limit))
	return c.fetchPage(ctx, q, cursor)
}

// fetchPage requests one page of /v0/servers with the given query, always
// asking for the latest version of each server so a server that published
// several versions appears once. Servers the registry marks deleted are
// dropped: for change detection they are gone.
func (c *Client) fetchPage(ctx context.Context, q url.Values, cursor string) ([]types.Server, string, error) {
	u, err := url.Parse(c.baseURL + "/v0/servers")
	if err != nil {
		return nil, "", fmt.Errorf("invalid base URL: %w", err)
	}

	q.Set("version", "latest")
	if cursor != "" {
		q.Set("cursor", cursor)
	}
	u.RawQuery = q.Encode()

	// Make request with retries
	var resp *http.Response
	var lastErr error

	for attempt := 0; attempt <= c.retryAttempts; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return nil, "", ctx.Err()
			case <-time.After(c.retryDelay * time.Duration(attempt)):
			}
			log.Debug().Int("attempt", attempt).Msg("Retrying request")
		}

		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
		if err != nil {
			return nil, "", fmt.Errorf("failed to create request: %w", err)
		}

		req.Header.Set("User-Agent", c.userAgent)
		req.Header.Set("Accept", "application/json")

		resp, lastErr = c.httpClient.Do(req)
		if lastErr == nil && resp.StatusCode == http.StatusOK {
			break
		}

		if resp != nil {
			resp.Body.Close()
			if resp.StatusCode >= 400 && resp.StatusCode < 500 {
				// Don't retry client errors
				break
			}
		}
	}

	if lastErr != nil {
		return nil, "", fmt.Errorf("request failed after retries: %w", lastErr)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
		return nil, "", fmt.Errorf("unexpected status %d: %s", resp.StatusCode, string(body))
	}

	var result struct {
		Servers  []registryEntry `json:"servers"`
		Metadata struct {
			NextCursor string `json:"nextCursor"`
			Count      int    `json:"count"`
		} `json:"metadata"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, "", fmt.Errorf("failed to decode response: %w", err)
	}

	servers := make([]types.Server, 0, len(result.Servers))
	for _, entry := range result.Servers {
		if entry.Meta.Official.Status == registryStatusDeleted {
			continue
		}
		servers = append(servers, entry.toServer())
	}

	return servers, result.Metadata.NextCursor, nil
}

// GetServer fetches a single server by name.
func (c *Client) GetServer(ctx context.Context, name string) (*types.Server, error) {
	ctx, span := tracer.Start(ctx, "GetServer", trace.WithAttributes(
		attribute.String("server_name", name),
	))
	defer span.End()

	u, err := url.Parse(c.baseURL + "/v0/servers/" + url.PathEscape(name) + "/versions/latest")
	if err != nil {
		return nil, fmt.Errorf("invalid URL: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("User-Agent", c.userAgent)
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		span.RecordError(err)
		return nil, fmt.Errorf("request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return nil, nil
	}

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
		return nil, fmt.Errorf("unexpected status %d: %s", resp.StatusCode, string(body))
	}

	var entry registryEntry
	if err := json.NewDecoder(resp.Body).Decode(&entry); err != nil {
		return nil, fmt.Errorf("failed to decode response: %w", err)
	}

	server := entry.toServer()
	return &server, nil
}

// GetServersUpdatedSince fetches servers updated since the given timestamp.
// This is more efficient than fetching all servers when only checking for updates.
func (c *Client) GetServersUpdatedSince(ctx context.Context, since time.Time) ([]types.Server, error) {
	ctx, span := tracer.Start(ctx, "GetServersUpdatedSince", trace.WithAttributes(
		attribute.String("since", since.Format(time.RFC3339)),
	))
	defer span.End()

	var allServers []types.Server
	var cursor string

	for {
		q := url.Values{}
		q.Set("limit", "100")
		q.Set("updated_since", since.Format(time.RFC3339))

		servers, nextCursor, err := c.fetchPage(ctx, q, cursor)
		if err != nil {
			span.RecordError(err)
			return nil, err
		}

		allServers = append(allServers, servers...)

		if nextCursor == "" {
			break
		}
		cursor = nextCursor
	}

	span.SetAttributes(attribute.Int("servers_updated", len(allServers)))
	return allServers, nil
}

// HealthCheck checks if the registry is reachable. The MCP Registry serves its
// health route under /v0.
func (c *Client) HealthCheck(ctx context.Context) error {
	ctx, span := tracer.Start(ctx, "HealthCheck")
	defer span.End()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/v0/health", nil)
	if err != nil {
		return fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("User-Agent", c.userAgent)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		span.RecordError(err)
		return fmt.Errorf("health check failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("unhealthy status: %d", resp.StatusCode)
	}

	return nil
}

// BaseURL returns the client's base URL.
func (c *Client) BaseURL() string {
	return c.baseURL
}
