// Package e2e provides end-to-end tests for the MCP Notify CLI.
package e2e

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nirholas/mcp-notify/pkg/types"
	"github.com/nirholas/mcp-notify/test/helpers"
)

var cliPath string

func TestMain(m *testing.M) {
	// Build the CLI binary for testing
	tmpDir, err := os.MkdirTemp("", "mcp-notify-cli-test")
	if err != nil {
		panic(err)
	}

	cliPath = filepath.Join(tmpDir, "mcp-notify-cli")
	cmd := exec.Command("go", "build", "-o", cliPath, "../../cmd/mcp-notify-cli")
	if output, err := cmd.CombinedOutput(); err != nil {
		os.RemoveAll(tmpDir)
		panic(string(output))
	}

	code := m.Run()
	helpers.StopShared()
	os.RemoveAll(tmpDir)
	os.Exit(code)
}

// runCLI executes the CLI with the given arguments and returns stdout, stderr, and error.
func runCLI(args ...string) (string, string, error) {
	cmd := exec.Command(cliPath, args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	return stdout.String(), stderr.String(), err
}

func TestCLIVersion(t *testing.T) {
	stdout, _, err := runCLI("version")
	require.NoError(t, err)
	assert.Contains(t, stdout, "mcp-notify-cli")
}

func TestCLIHelp(t *testing.T) {
	stdout, _, err := runCLI("--help")
	require.NoError(t, err)

	// Check for expected commands
	assert.Contains(t, stdout, "changes")
	assert.Contains(t, stdout, "watch")
	assert.Contains(t, stdout, "subscribe")
	assert.Contains(t, stdout, "subscriptions")
	assert.Contains(t, stdout, "servers")
	assert.Contains(t, stdout, "diff")
	assert.Contains(t, stdout, "completion")
}

func TestCLIChangesHelp(t *testing.T) {
	stdout, _, err := runCLI("changes", "--help")
	require.NoError(t, err)

	assert.Contains(t, stdout, "changes")
	assert.Contains(t, stdout, "--output")
	assert.Contains(t, stdout, "--limit")
}

func TestCLISubscribeHelp(t *testing.T) {
	stdout, _, err := runCLI("subscribe", "--help")
	require.NoError(t, err)

	assert.Contains(t, stdout, "subscribe")
	assert.Contains(t, stdout, "--filter")
	assert.Contains(t, stdout, "--name")
}

func TestCLIServersHelp(t *testing.T) {
	stdout, _, err := runCLI("servers", "--help")
	require.NoError(t, err)

	assert.Contains(t, stdout, "servers")
}

func TestCLIServersListHelp(t *testing.T) {
	stdout, _, err := runCLI("servers", "list", "--help")
	require.NoError(t, err)

	assert.Contains(t, stdout, "--output")
}

func TestCLIDiffHelp(t *testing.T) {
	stdout, _, err := runCLI("diff", "--help")
	require.NoError(t, err)

	assert.Contains(t, stdout, "diff")
}

func TestCLIConfigHelp(t *testing.T) {
	stdout, _, err := runCLI("config", "--help")
	require.NoError(t, err)

	assert.Contains(t, stdout, "config")
	assert.Contains(t, stdout, "show")
	assert.Contains(t, stdout, "set")
}

func TestCLICompletionBash(t *testing.T) {
	stdout, _, err := runCLI("completion", "bash")
	require.NoError(t, err)
	assert.Contains(t, stdout, "bash")
}

func TestCLICompletionZsh(t *testing.T) {
	stdout, _, err := runCLI("completion", "zsh")
	require.NoError(t, err)
	assert.Contains(t, stdout, "zsh")
}

func TestCLICompletionFish(t *testing.T) {
	stdout, _, err := runCLI("completion", "fish")
	require.NoError(t, err)
	assert.Contains(t, stdout, "fish")
}

func TestCLICompletionPowerShell(t *testing.T) {
	stdout, _, err := runCLI("completion", "powershell")
	require.NoError(t, err)
	// PowerShell completions have specific structure
	assert.NotEmpty(t, stdout)
}

func TestCLIInvalidCommand(t *testing.T) {
	_, stderr, err := runCLI("nonexistent")
	assert.Error(t, err)
	assert.Contains(t, stderr, "unknown command")
}

func TestCLINoArgs(t *testing.T) {
	stdout, _, err := runCLI()
	require.NoError(t, err)
	// Should show help
	assert.Contains(t, stdout, "MCP Notify CLI")
}

func TestCLISubscriptionsSubcommands(t *testing.T) {
	stdout, _, err := runCLI("subscriptions", "--help")
	require.NoError(t, err)

	assert.Contains(t, stdout, "list")
	assert.Contains(t, stdout, "show")
	assert.Contains(t, stdout, "delete")
	assert.Contains(t, stdout, "pause")
	assert.Contains(t, stdout, "resume")
}

func TestCLIServersSubcommands(t *testing.T) {
	stdout, _, err := runCLI("servers", "--help")
	require.NoError(t, err)

	assert.Contains(t, stdout, "list")
	assert.Contains(t, stdout, "show")
	assert.Contains(t, stdout, "history")
}

func TestCLIConfigSubcommands(t *testing.T) {
	stdout, _, err := runCLI("config", "--help")
	require.NoError(t, err)

	assert.Contains(t, stdout, "show")
	assert.Contains(t, stdout, "set")
}

// TestCLIExitCodes tests that appropriate exit codes are returned
func TestCLIExitCodes(t *testing.T) {
	testCases := []struct {
		name        string
		args        []string
		expectError bool
	}{
		{"help", []string{"--help"}, false},
		{"version", []string{"version"}, false},
		{"invalid command", []string{"invalid-command"}, true},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			_, _, err := runCLI(tc.args...)
			if tc.expectError {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
			}
		})
	}
}

// TestCLIWatchHelp tests the watch command help
func TestCLIWatchHelp(t *testing.T) {
	stdout, _, err := runCLI("watch", "--help")
	require.NoError(t, err)

	assert.Contains(t, stdout, "watch")
	assert.Contains(t, stdout, "--interval")
	assert.Contains(t, stdout, "--output")
}

// seededSession is a CLI pointed at a real API that holds two changes.
func seededSession(t *testing.T) *cliSession {
	t.Helper()
	env := helpers.StartAPI(t, true)
	now := time.Now().UTC()
	env.SeedChange(t, "io.example/weather", "Weather forecasts", types.ChangeTypeNew, now)
	env.SeedChange(t, "io.example/maps", "Map tiles", types.ChangeTypeUpdated, now.Add(-time.Minute))
	return newCLISession(t, "", env)
}

func TestCLIChangesPrintsEveryOutputFormatFromTheRealAPI(t *testing.T) {
	cli := seededSession(t)

	stdout, stderr, err := cli.run("changes", "--output", "json")
	require.NoError(t, err, stderr)
	var changes []types.Change
	require.NoError(t, json.Unmarshal([]byte(stdout), &changes), stdout)
	require.Len(t, changes, 2)
	assert.Equal(t, "io.example/weather", changes[0].ServerName, "newest first")

	stdout, stderr, err = cli.run("changes", "--output", "yaml")
	require.NoError(t, err, stderr)
	assert.Contains(t, stdout, "io.example/weather")
	assert.Contains(t, stdout, "io.example/maps")
	assert.False(t, strings.HasPrefix(strings.TrimSpace(stdout), "["), "yaml must not be JSON: %s", stdout)

	stdout, stderr, err = cli.run("changes", "--output", "table", "--no-color")
	require.NoError(t, err, stderr)
	assert.Contains(t, stdout, "io.example/weather")
	assert.Contains(t, stdout, "io.example/maps")
}

func TestCLIRefusesAnUnknownOutputFormat(t *testing.T) {
	cli := seededSession(t)

	stdout, stderr, err := cli.run("changes", "--output", "xml")
	require.Error(t, err, "an unknown format must not silently print a table: %s", stdout)
	assert.Contains(t, stderr, "xml")
	assert.Contains(t, stderr, "table, json, yaml")
}

func TestCLIUsesTheConfiguredDefaultOutput(t *testing.T) {
	cli := seededSession(t)

	_, stderr, err := cli.run("config", "set", "default_output", "json")
	require.NoError(t, err, stderr)

	stdout, stderr, err := cli.run("changes")
	require.NoError(t, err, stderr)
	var changes []types.Change
	require.NoError(t, json.Unmarshal([]byte(stdout), &changes), "default_output: json must apply when --output is not given: %s", stdout)
	assert.Len(t, changes, 2)

	stdout, stderr, err = cli.run("changes", "--output", "yaml")
	require.NoError(t, err, stderr)
	assert.Error(t, json.Unmarshal([]byte(stdout), &changes), "an explicit --output must beat the configured default")
}

func TestCLIConfigSetShowAndPathUseTheConfigFile(t *testing.T) {
	cli := seededSession(t)

	stdout, stderr, err := cli.run("config", "path")
	require.NoError(t, err, stderr)
	assert.Equal(t, cli.config, strings.TrimSpace(stdout))

	_, stderr, err = cli.run("config", "set", "endpoint", "http://api.example.test:8080")
	require.NoError(t, err, stderr)
	stdout, stderr, err = cli.run("config", "show")
	require.NoError(t, err, stderr)
	assert.Contains(t, stdout, "http://api.example.test:8080")

	written, err := os.ReadFile(cli.config)
	require.NoError(t, err)
	assert.Contains(t, string(written), "api_endpoint: http://api.example.test:8080")

	_, stderr, err = cli.run("config", "set", "no_such_key", "1")
	require.Error(t, err)
	assert.Contains(t, stderr, "unknown config key")
}

func TestCLIConfigShowHidesTheAPIKey(t *testing.T) {
	env := helpers.StartAPI(t, true)
	cli := newCLISession(t, "super-secret-key-123", env)

	stdout, stderr, err := cli.run("config", "show")
	require.NoError(t, err, stderr)
	assert.NotContains(t, stdout, "super-secret-key-123")
}

func TestCLIServersListReadsTheRegistry(t *testing.T) {
	registry := helpers.StartRegistry(t, []helpers.RegistryServer{
		{Name: "io.example/weather", Description: "Weather forecasts", Version: "1.1.0"},
		{Name: "io.example/maps", Description: "Map tiles", Version: "2.0.0"},
	})
	env := helpers.StartAPI(t, true)
	cli := newCLISession(t, "", env)
	_, stderr, err := cli.run("config", "set", "registry_url", registry)
	require.NoError(t, err, stderr)

	stdout, stderr, err := cli.run("servers", "list", "--output", "json")
	require.NoError(t, err, stderr)
	var servers []types.Server
	require.NoError(t, json.Unmarshal([]byte(stdout), &servers), stdout)
	var names []string
	for _, s := range servers {
		names = append(names, s.Name)
	}
	assert.ElementsMatch(t, []string{"io.example/weather", "io.example/maps"}, names)
}

func TestCLIServersListNamesTheRegistryItCouldNotReach(t *testing.T) {
	env := helpers.StartAPI(t, true)
	cli := newCLISession(t, "", env)

	_, stderr, err := cli.run("servers", "list")
	require.Error(t, err)
	assert.Contains(t, stderr, "failed to list servers")
	assert.Contains(t, stderr, "127.0.0.1:9")
}

func TestCLIChangesReportsWhenNeitherTheAPINorTheRegistryAnswers(t *testing.T) {
	env := helpers.StartAPI(t, true)
	cli := newCLISession(t, "", env)
	_, stderr, err := cli.run("config", "set", "endpoint", "http://127.0.0.1:9")
	require.NoError(t, err, stderr)

	_, stderr, err = cli.run("changes")
	require.Error(t, err)
	assert.Contains(t, stderr, "Could not connect to API")
	assert.Contains(t, stderr, "failed to fetch changes")
}

func TestCLISubscribeNeedsAtLeastOneChannel(t *testing.T) {
	env := helpers.StartAPI(t, true)
	cli := newCLISession(t, "", env)

	_, stderr, err := cli.run("subscribe", "--name", "no channels")
	require.Error(t, err)
	assert.Contains(t, stderr, "at least one notification channel is required")
}

func TestCLISubscribeCreatesARealSubscription(t *testing.T) {
	env := helpers.StartAPI(t, true)
	cli := newCLISession(t, "", env)

	stdout, stderr, err := cli.run("subscribe", "--name", "from cli", "--webhook", "http://127.0.0.1:1/hook", "--filter", "defi")
	require.NoError(t, err, stderr)
	assert.Contains(t, stdout, "Subscription created")

	subs, total, err := env.DB.ListSubscriptions(context.Background(), 10, 0)
	require.NoError(t, err)
	require.Equal(t, 1, total)
	assert.Equal(t, "from cli", subs[0].Name)
}
