// Command recent-servers prints the MCP servers that were published or updated
// in the official MCP Registry during the last few hours.
//
// It needs no database and no running mcp-notify instance: it talks straight
// to the registry through the same client the daemon uses.
//
//	go run ./examples/recent-servers --since 6h --keyword weather
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/nirholas/mcp-notify/internal/config"
	"github.com/nirholas/mcp-notify/internal/registry"
)

func main() {
	since := flag.Duration("since", 6*time.Hour, "look back this far")
	keyword := flag.String("keyword", "", "only show servers whose name or description contains this text")
	limit := flag.Int("limit", 20, "maximum number of servers to print")
	registryURL := flag.String("registry", "https://registry.modelcontextprotocol.io", "MCP Registry base URL")
	flag.Parse()

	client := registry.NewClient(config.RegistryConfig{
		URL:           *registryURL,
		Timeout:       30 * time.Second,
		RetryAttempts: 2,
		RetryDelay:    time.Second,
		UserAgent:     "mcp-notify-example-recent-servers",
	})

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	if err := run(ctx, os.Stdout, client, time.Now().Add(-*since), *keyword, *limit); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

// run writes the newest-first list of servers touched since the cutoff. A
// server whose first publication is after the cutoff is labelled "new",
// anything else "updated".
func run(ctx context.Context, w io.Writer, client *registry.Client, since time.Time, keyword string, limit int) error {
	servers, err := client.GetServersUpdatedSince(ctx, since)
	if err != nil {
		return fmt.Errorf("fetch servers updated since %s: %w", since.Format(time.RFC3339), err)
	}

	keyword = strings.ToLower(keyword)
	var shown int

	sort.Slice(servers, func(i, j int) bool { return servers[i].UpdatedAt.After(servers[j].UpdatedAt) })

	for _, s := range servers {
		if keyword != "" && !strings.Contains(strings.ToLower(s.Name+" "+s.Description), keyword) {
			continue
		}
		label := "updated"
		if s.CreatedAt.After(since) {
			label = "new"
		}
		version := ""
		if s.VersionDetail != nil {
			version = s.VersionDetail.Version
		}
		fmt.Fprintf(w, "%-8s %-50s %-12s %s\n", label, s.Name, version, s.UpdatedAt.Format(time.RFC3339))

		shown++
		if limit > 0 && shown >= limit {
			break
		}
	}

	if shown == 0 {
		fmt.Fprintf(w, "No matching servers changed since %s.\n", since.Format(time.RFC3339))
	}
	return nil
}
