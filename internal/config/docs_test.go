package config

import (
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

// These tests keep every written description of the configuration true: a
// variable named in the docs, compose files, Helm chart or Dockerfile must be
// one the daemon reads, and every YAML sample must use keys the daemon knows.

const repoRoot = "../.."

// Variables that start with MCP_WATCH_ but are not daemon configuration.
var otherVars = map[string]string{
	"MCP_WATCH_ENV":     "read directly by cmd/mcp-notify/main.go to pick development or production behaviour",
	"MCP_WATCH_API_KEY": "the name used by the client scripts in docs/DEMO.md, not read by any binary",
}

// Names the daemon does not read, which earlier docs and the Helm chart used.
var phantomVars = regexp.MustCompile(`(?:^|[^A-Za-z0-9_])(LOG_LEVEL|POLL_INTERVAL|REQUEST_TIMEOUT|METRICS_ENABLED|CORS_ORIGINS|API_SECRET_KEY|SMTP_HOST|SMTP_PORT|SMTP_USER|SMTP_USERNAME|SMTP_PASSWORD|SMTP_FROM|SMTP_TLS)(?:[^A-Za-z0-9_]|$)`)

// A name ending in _* is a wildcard for a family of variables, not one name.
var prefixedVar = regexp.MustCompile(`MCP_WATCH_[A-Z0-9_]*[A-Z0-9](_\*)?`)

var skipDirs = map[string]bool{".git": true, "node_modules": true, "site": true, "dist": true, "vendor": true, ".venv": true}

// documentFiles returns the repository files that describe configuration.
func documentFiles(t *testing.T) []string {
	t.Helper()
	var files []string
	err := filepath.WalkDir(repoRoot, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if skipDirs[d.Name()] {
				return filepath.SkipDir
			}
			return nil
		}
		name := d.Name()
		if name == "CHANGELOG.md" {
			return nil
		}
		switch filepath.Ext(name) {
		case ".md", ".txt", ".yaml", ".yml", ".tpl", ".sh", ".example":
			files = append(files, path)
		default:
			if strings.HasPrefix(name, "Dockerfile") || name == "Makefile" {
				files = append(files, path)
			}
		}
		return nil
	})
	require.NoError(t, err)
	require.NotEmpty(t, files)
	return files
}

func TestDocumentedEnvironmentVariablesAreReadByTheDaemon(t *testing.T) {
	known := map[string]bool{}
	for _, name := range EnvVars() {
		known[name] = true
	}
	for name := range otherVars {
		known[name] = true
	}
	for _, path := range documentFiles(t) {
		data, err := os.ReadFile(path)
		require.NoError(t, err)
		for i, line := range strings.Split(string(data), "\n") {
			for _, m := range prefixedVar.FindAllStringSubmatch(line, -1) {
				name := m[0]
				if m[1] != "" {
					continue
				}
				assert.True(t, known[name], "%s:%d names %s, which the daemon does not read (see config.EnvVars)", path, i+1, name)
			}
			if m := phantomVars.FindStringSubmatch(line); m != nil && !strings.Contains(line, "MCP_WATCH_"+m[1]) {
				assert.Fail(t, "unprefixed variable", "%s:%d names %s, which the daemon does not read; use the MCP_WATCH_ form listed by config.EnvVars", path, i+1, m[1])
			}
		}
	}
}

var yamlFence = regexp.MustCompile("^\\s*```ya?ml\\b")

// yamlBlocks returns the body of every fenced yaml block in a markdown file,
// keyed by the line the fence opens on.
func yamlBlocks(text string) map[int]string {
	blocks := map[int]string{}
	var body []string
	open := 0
	for i, line := range strings.Split(text, "\n") {
		switch {
		case open == 0 && yamlFence.MatchString(line):
			open, body = i+1, nil
		case open != 0 && strings.TrimSpace(line) == "```":
			blocks[open] = strings.Join(body, "\n")
			open = 0
		case open != 0:
			body = append(body, line)
		}
	}
	return blocks
}

var configRoots = map[string]bool{
	"server": true, "registry": true, "database": true, "redis": true,
	"notifications": true, "telemetry": true, "log_level": true,
}

// Top-level keys of compose files, Helm values, Kubernetes manifests and
// Prometheus config, which can contain a "redis" or "database" key of their own.
var foreignRoots = map[string]bool{
	"services": true, "version": true, "volumes": true, "networks": true, "replicaCount": true,
	"image": true, "apiVersion": true, "global": true, "scrape_configs": true,
}

// configSnippets finds the YAML blocks in the docs that show daemon
// configuration. A block is one when a top-level key is a config section;
// compose files, Helm values and Kubernetes manifests are not.
func configSnippets(t *testing.T) map[string]string {
	t.Helper()
	snippets := map[string]string{}
	for _, path := range documentFiles(t) {
		if filepath.Ext(path) != ".md" && filepath.Ext(path) != ".txt" {
			continue
		}
		data, err := os.ReadFile(path)
		require.NoError(t, err)
		for line, body := range yamlBlocks(string(data)) {
			var doc map[string]any
			if yaml.Unmarshal([]byte(body), &doc) != nil {
				continue
			}
			isConfig := false
			for key := range doc {
				if foreignRoots[key] {
					isConfig = false
					break
				}
				isConfig = isConfig || configRoots[key]
			}
			if isConfig {
				snippets[path+":"+strconv.Itoa(line)] = body
			}
		}
	}
	return snippets
}

func TestConfigSnippetsInTheDocsUseKeysTheDaemonReads(t *testing.T) {
	snippets := configSnippets(t)
	require.GreaterOrEqual(t, len(snippets), 6, "expected the docs to show several config samples")
	for where, body := range snippets {
		unknown, err := UnknownKeys([]byte(body))
		require.NoError(t, err, where)
		assert.Empty(t, unknown, "%s shows keys the daemon does not read", where)
	}
}

// Each sample must also load and validate once a database URL is supplied, so
// a documented value (a port, a sender address) cannot be one the daemon rejects.
func TestConfigSnippetsInTheDocsLoadAndValidate(t *testing.T) {
	for where, body := range configSnippets(t) {
		t.Run(where, func(t *testing.T) {
			_, err := loadWith(t, body, map[string]string{"DATABASE_URL": dbURL})
			require.NoError(t, err)
		})
	}
}

// The reference page is the one place that lists every variable, so it must
// name all of them. Adding a key without documenting it fails here.
func TestTheConfigurationReferenceListsEveryEnvironmentVariable(t *testing.T) {
	data, err := os.ReadFile(repoRoot + "/docs/deployment/configuration.md")
	require.NoError(t, err)
	page := string(data)
	for _, name := range EnvVars() {
		assert.Contains(t, page, "`"+name+"`", "docs/deployment/configuration.md does not list %s", name)
	}
	for _, key := range configKeys() {
		assert.Contains(t, page, "`"+key+"`", "docs/deployment/configuration.md does not list the key %s", key)
	}
}

// The CLI has its own file, ~/.mcp-notify/config.yaml, with different keys. A
// YAML block whose top-level keys are CLI keys must use only keys it reads.
func TestCLIConfigSnippetsInTheDocsUseKeysTheCLIReads(t *testing.T) {
	known := map[string]bool{}
	typ := reflect.TypeOf(CLIConfig{})
	for i := 0; i < typ.NumField(); i++ {
		known[strings.Split(typ.Field(i).Tag.Get("yaml"), ",")[0]] = true
	}
	checked := 0
	for _, path := range documentFiles(t) {
		if filepath.Ext(path) != ".md" {
			continue
		}
		data, err := os.ReadFile(path)
		require.NoError(t, err)
		for line, body := range yamlBlocks(string(data)) {
			var doc map[string]any
			if yaml.Unmarshal([]byte(body), &doc) != nil || !(has(doc, "api_endpoint") || has(doc, "api_key")) {
				continue
			}
			checked++
			for key := range doc {
				assert.True(t, known[key], "%s:%d shows CLI key %q, which the CLI does not read", path, line, key)
			}
		}
	}
	assert.GreaterOrEqual(t, checked, 2)
}

func has(doc map[string]any, key string) bool {
	_, ok := doc[key]
	return ok
}
