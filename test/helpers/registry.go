package helpers

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
)

// RegistryServer is one entry served by StartRegistry.
type RegistryServer struct {
	Name        string
	Description string
	Version     string
}

// StartRegistry serves the subset of the MCP Registry v0 HTTP API that the
// daemon reads: the health probe, the paged server list (with the registry's `search` name match
// and `limit`) and the latest version of one server. The MCP Registry is an
// external system the daemon only reads from, so this is a faithful stand-in
// for it and nothing else. It returns the base URL.
func StartRegistry(t *testing.T, servers []RegistryServer) string {
	t.Helper()

	entry := func(s RegistryServer) map[string]any {
		return map[string]any{
			"server": map[string]any{
				"name":        s.Name,
				"description": s.Description,
				"version":     s.Version,
			},
			"_meta": map[string]any{"io.modelcontextprotocol.registry/official": map[string]any{
				"status":      "active",
				"publishedAt": "2026-11-26T09:35:04Z",
				"updatedAt":   "2026-11-30T02:53:33Z",
				"isLatest":    true,
			}},
		}
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/v0/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	})
	mux.HandleFunc("/v0/servers", func(w http.ResponseWriter, r *http.Request) {
		search := strings.ToLower(r.URL.Query().Get("search"))
		limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
		var out []map[string]any
		for _, s := range servers {
			if search != "" && !strings.Contains(strings.ToLower(s.Name), search) {
				continue
			}
			if limit > 0 && len(out) >= limit {
				break
			}
			out = append(out, entry(s))
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"servers":  out,
			"metadata": map[string]any{"count": len(out)},
		})
	})
	mux.HandleFunc("/v0/servers/", func(w http.ResponseWriter, r *http.Request) {
		rest := strings.TrimPrefix(r.URL.Path, "/v0/servers/")
		name := strings.TrimSuffix(rest, "/versions/latest")
		for _, s := range servers {
			if s.Name == name {
				w.Header().Set("Content-Type", "application/json")
				_ = json.NewEncoder(w).Encode(entry(s))
				return
			}
		}
		http.NotFound(w, r)
	})

	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv.URL
}
