package config

import (
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// envVars is every variable the daemon can read. Tests clear them all so a
// developer's shell cannot change a result.
var envVars = []string{
	"DATABASE_URL", "REDIS_URL", "PORT",
	"MCP_WATCH_DATABASE_URL", "MCP_WATCH_REDIS_URL", "MCP_WATCH_LOG_LEVEL",
	"MCP_WATCH_SERVER_HOST", "MCP_WATCH_SERVER_PORT", "MCP_WATCH_SERVER_CORS_ORIGINS",
	"MCP_WATCH_REGISTRY_URL", "MCP_WATCH_REGISTRY_POLL_INTERVAL", "MCP_WATCH_REGISTRY_TIMEOUT",
	"MCP_WATCH_SMTP_HOST", "MCP_WATCH_SMTP_PORT", "MCP_WATCH_SMTP_USERNAME",
	"MCP_WATCH_SMTP_PASSWORD", "MCP_WATCH_SMTP_FROM", "MCP_WATCH_SMTP_TLS",
	"MCP_WATCH_NOTIFICATIONS_EMAIL_ENABLED", "MCP_WATCH_NOTIFICATIONS_EMAIL_SMTP_HOST",
	"MCP_WATCH_NOTIFICATIONS_EMAIL_SMTP_PORT", "MCP_WATCH_NOTIFICATIONS_EMAIL_SMTP_USERNAME",
	"MCP_WATCH_NOTIFICATIONS_EMAIL_SMTP_PASSWORD", "MCP_WATCH_NOTIFICATIONS_EMAIL_SMTP_FROM",
	"MCP_WATCH_NOTIFICATIONS_ALLOW_PRIVATE_TARGETS",
	"MCP_WATCH_TELEMETRY_METRICS_ENABLED", "MCP_WATCH_TELEMETRY_METRICS_PORT",
	"MCP_WATCH_TELEMETRY_TRACING_ENABLED", "MCP_WATCH_TELEMETRY_TRACING_ENDPOINT",
}

// isolate runs a test in an empty directory and home with none of the
// daemon's variables set, so Load sees only what the test provides.
func isolate(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Chdir(dir)
	t.Setenv("HOME", dir)
	for _, name := range envVars {
		t.Setenv(name, "")
	}
	SetConfigFile("")
	t.Cleanup(func() { SetConfigFile("") })
	return dir
}

// loadWith loads the config with the given variables set and an optional YAML
// file.
func loadWith(t *testing.T, yaml string, env map[string]string) (*Config, error) {
	t.Helper()
	dir := isolate(t)
	if yaml != "" {
		path := filepath.Join(dir, "config.yaml")
		require.NoError(t, os.WriteFile(path, []byte(yaml), 0o600))
		SetConfigFile(path)
	}
	for name, value := range env {
		t.Setenv(name, value)
	}
	return Load()
}

const dbURL = "postgres://u:p@db:5432/mcp?sslmode=disable"

// The daemon has to start from its defaults plus a database URL: nothing else
// is mandatory.
func TestDefaultsPlusADatabaseURLLoadAndValidate(t *testing.T) {
	cfg, err := loadWith(t, "", map[string]string{"MCP_WATCH_DATABASE_URL": dbURL})
	require.NoError(t, err)

	assert.Equal(t, dbURL, cfg.Database.URL)
	assert.Equal(t, 8080, cfg.Server.Port)
	assert.Equal(t, "https://registry.modelcontextprotocol.io", cfg.Registry.URL)
	assert.Equal(t, 5*time.Minute, cfg.Registry.PollInterval)
	assert.Equal(t, "info", cfg.LogLevel)
	assert.False(t, cfg.Notifications.Email.Enabled,
		"email must be off until the operator configures SMTP, otherwise a default install accepts email subscriptions it can never deliver")
}

func TestTheDatabaseURLIsTheOnlyRequiredSetting(t *testing.T) {
	_, err := loadWith(t, "", nil)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "database.url")
	assert.Contains(t, err.Error(), "MCP_WATCH_DATABASE_URL")
}

func TestEmailEnabledNeedsAHostAndASender(t *testing.T) {
	base := map[string]string{"MCP_WATCH_DATABASE_URL": dbURL}
	with := func(extra map[string]string) map[string]string {
		out := map[string]string{}
		for k, v := range base {
			out[k] = v
		}
		for k, v := range extra {
			out[k] = v
		}
		return out
	}

	cases := []struct {
		name    string
		yaml    string
		env     map[string]string
		wantErr []string
	}{
		{
			name:    "enabled with nothing else names both missing keys",
			yaml:    "notifications:\n  email:\n    enabled: true\n",
			env:     base,
			wantErr: []string{"notifications.email.smtp.host", "notifications.email.smtp.from"},
		},
		{
			name:    "enabled with a host but no sender",
			yaml:    "notifications:\n  email:\n    enabled: true\n    smtp:\n      host: smtp.example.com\n",
			env:     base,
			wantErr: []string{"notifications.email.smtp.from"},
		},
		{
			name:    "enabled with a sender but no host",
			yaml:    "notifications:\n  email:\n    enabled: true\n    smtp:\n      from: notify@example.com\n",
			env:     base,
			wantErr: []string{"notifications.email.smtp.host"},
		},
		{
			name:    "sender that is not an address",
			yaml:    "notifications:\n  email:\n    enabled: true\n    smtp:\n      host: smtp.example.com\n      from: not-an-address\n",
			env:     base,
			wantErr: []string{"notifications.email.smtp.from"},
		},
		{
			name:    "port out of range",
			yaml:    "notifications:\n  email:\n    enabled: true\n    smtp:\n      host: smtp.example.com\n      from: notify@example.com\n      port: 70000\n",
			env:     base,
			wantErr: []string{"notifications.email.smtp.port"},
		},
		{
			name: "enabled through the environment is checked too",
			env:  with(map[string]string{"MCP_WATCH_NOTIFICATIONS_EMAIL_ENABLED": "true"}),
			wantErr: []string{
				"notifications.email.smtp.host", "notifications.email.smtp.from",
			},
		},
		{
			name: "enabled and complete",
			yaml: "notifications:\n  email:\n    enabled: true\n    smtp:\n      host: smtp.example.com\n      from: notify@example.com\n",
			env:  base,
		},
		{
			name: "a sender with a display name is accepted",
			yaml: "notifications:\n  email:\n    enabled: true\n    smtp:\n      host: smtp.example.com\n      from: \"MCP Notify <notify@example.com>\"\n",
			env:  base,
		},
		{
			name: "disabled needs no smtp settings at all",
			yaml: "notifications:\n  email:\n    enabled: false\n",
			env:  base,
		},
		{
			name: "disabled ignores a half-filled smtp block",
			yaml: "notifications:\n  email:\n    enabled: false\n    smtp:\n      host: smtp.example.com\n",
			env:  base,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := loadWith(t, tc.yaml, tc.env)
			if len(tc.wantErr) == 0 {
				require.NoError(t, err)
				return
			}
			require.Error(t, err)
			for _, key := range tc.wantErr {
				assert.Contains(t, err.Error(), key)
			}
		})
	}
}

// Every variable the documentation names must reach the field it claims to.
func TestEveryDocumentedEnvironmentVariableIsHonoured(t *testing.T) {
	cases := []struct {
		env   map[string]string
		check func(t *testing.T, c *Config)
	}{
		{map[string]string{"MCP_WATCH_DATABASE_URL": dbURL}, func(t *testing.T, c *Config) { assert.Equal(t, dbURL, c.Database.URL) }},
		{map[string]string{"DATABASE_URL": dbURL}, func(t *testing.T, c *Config) { assert.Equal(t, dbURL, c.Database.URL) }},
		{map[string]string{"MCP_WATCH_DATABASE_URL": dbURL, "DATABASE_URL": "postgres://other/x"}, func(t *testing.T, c *Config) { assert.Equal(t, dbURL, c.Database.URL, "the prefixed name wins") }},
		{map[string]string{"MCP_WATCH_REDIS_URL": "redis://r:6379/1"}, func(t *testing.T, c *Config) { assert.Equal(t, "redis://r:6379/1", c.Redis.URL) }},
		{map[string]string{"REDIS_URL": "redis://r:6379/2"}, func(t *testing.T, c *Config) { assert.Equal(t, "redis://r:6379/2", c.Redis.URL) }},
		{map[string]string{"PORT": "9191"}, func(t *testing.T, c *Config) { assert.Equal(t, 9191, c.Server.Port) }},
		{map[string]string{"MCP_WATCH_SERVER_PORT": "9292"}, func(t *testing.T, c *Config) { assert.Equal(t, 9292, c.Server.Port) }},
		{map[string]string{"MCP_WATCH_SERVER_PORT": "9292", "PORT": "9191"}, func(t *testing.T, c *Config) { assert.Equal(t, 9292, c.Server.Port, "the prefixed name wins") }},
		{map[string]string{"MCP_WATCH_SERVER_HOST": "127.0.0.1"}, func(t *testing.T, c *Config) { assert.Equal(t, "127.0.0.1", c.Server.Host) }},
		{map[string]string{"MCP_WATCH_SERVER_CORS_ORIGINS": "https://a.example,https://b.example"}, func(t *testing.T, c *Config) {
			assert.Equal(t, []string{"https://a.example", "https://b.example"}, c.Server.CORS.Origins)
		}},
		{map[string]string{"MCP_WATCH_LOG_LEVEL": "debug"}, func(t *testing.T, c *Config) { assert.Equal(t, "debug", c.LogLevel) }},
		{map[string]string{"MCP_WATCH_REGISTRY_URL": "https://registry.example.test"}, func(t *testing.T, c *Config) { assert.Equal(t, "https://registry.example.test", c.Registry.URL) }},
		{map[string]string{"MCP_WATCH_REGISTRY_POLL_INTERVAL": "90s"}, func(t *testing.T, c *Config) { assert.Equal(t, 90*time.Second, c.Registry.PollInterval) }},
		{map[string]string{"MCP_WATCH_REGISTRY_TIMEOUT": "45s"}, func(t *testing.T, c *Config) { assert.Equal(t, 45*time.Second, c.Registry.Timeout) }},
		{map[string]string{"MCP_WATCH_NOTIFICATIONS_ALLOW_PRIVATE_TARGETS": "true"}, func(t *testing.T, c *Config) { assert.True(t, c.Notifications.AllowPrivateTargets) }},
		{map[string]string{"MCP_WATCH_TELEMETRY_METRICS_ENABLED": "false"}, func(t *testing.T, c *Config) { assert.False(t, c.Telemetry.Metrics.Enabled) }},
		{map[string]string{"MCP_WATCH_TELEMETRY_METRICS_PORT": "9191"}, func(t *testing.T, c *Config) { assert.Equal(t, 9191, c.Telemetry.Metrics.Port) }},
		{map[string]string{"MCP_WATCH_TELEMETRY_TRACING_ENABLED": "true", "MCP_WATCH_TELEMETRY_TRACING_ENDPOINT": "otel:4317"}, func(t *testing.T, c *Config) {
			assert.True(t, c.Telemetry.Tracing.Enabled)
			assert.Equal(t, "otel:4317", c.Telemetry.Tracing.Endpoint)
		}},
	}
	smtp := map[string]string{
		"HOST": "smtp.example.com", "PORT": "2525", "USERNAME": "mailer", "PASSWORD": "s3cret", "FROM": "notify@example.com",
	}
	emailOn := map[string]string{"MCP_WATCH_NOTIFICATIONS_EMAIL_ENABLED": "true"}
	checkSMTP := func(t *testing.T, c *Config) {
		s := c.Notifications.Email.SMTP
		assert.True(t, c.Notifications.Email.Enabled)
		assert.Equal(t, "smtp.example.com", s.Host)
		assert.Equal(t, 2525, s.Port)
		assert.Equal(t, "mailer", s.Username)
		assert.Equal(t, "s3cret", s.Password)
		assert.Equal(t, "notify@example.com", s.From)
	}
	short, full := map[string]string{}, map[string]string{}
	for k, v := range emailOn {
		short[k], full[k] = v, v
	}
	for k, v := range smtp {
		short["MCP_WATCH_SMTP_"+k] = v
		full["MCP_WATCH_NOTIFICATIONS_EMAIL_SMTP_"+k] = v
	}
	cases = append(cases,
		struct {
			env   map[string]string
			check func(t *testing.T, c *Config)
		}{short, checkSMTP},
		struct {
			env   map[string]string
			check func(t *testing.T, c *Config)
		}{full, checkSMTP},
	)

	for _, tc := range cases {
		env := map[string]string{"MCP_WATCH_DATABASE_URL": dbURL}
		var names []string
		for k, v := range tc.env {
			env[k] = v
			names = append(names, k)
		}
		sort.Strings(names)
		t.Run(strings.Join(names, "+"), func(t *testing.T) {
			cfg, err := loadWith(t, "", env)
			require.NoError(t, err)
			tc.check(t, cfg)
		})
	}
}

// The environment beats the file, so a secret can stay out of the file.
func TestEnvironmentOverridesTheFile(t *testing.T) {
	cfg, err := loadWith(t, "database:\n  url: postgres://file/db\nnotifications:\n  email:\n    smtp:\n      password: from-file\n",
		map[string]string{"MCP_WATCH_DATABASE_URL": dbURL, "MCP_WATCH_SMTP_PASSWORD": "from-env"})
	require.NoError(t, err)
	assert.Equal(t, dbURL, cfg.Database.URL)
	assert.Equal(t, "from-env", cfg.Notifications.Email.SMTP.Password)
}

// The sample configuration is what operators copy, so it must load.
func TestTheExampleConfigLoadsAndValidates(t *testing.T) {
	example, err := filepath.Abs("../../config.example.yaml")
	require.NoError(t, err)
	isolate(t)
	SetConfigFile(example)

	cfg, err := Load()
	require.NoError(t, err)
	assert.Equal(t, 8080, cfg.Server.Port)
	assert.False(t, cfg.Notifications.Email.Enabled, "the sample must not enable email against smtp.example.com")
}

// Other settings that only make sense together are checked at load too, so a
// bad combination stops the daemon with a message instead of failing later.
func TestOtherCrossFieldSettingsAreChecked(t *testing.T) {
	cases := []struct {
		name    string
		yaml    string
		wantErr string
	}{
		{"tracing without an endpoint", "telemetry:\n  tracing:\n    enabled: true\n", "telemetry.tracing.endpoint"},
		{"tracing with an endpoint", "telemetry:\n  tracing:\n    enabled: true\n    endpoint: otel:4318\n", ""},
		{"tracing off needs no endpoint", "telemetry:\n  tracing:\n    enabled: false\n", ""},
		{"unknown log level", "log_level: verbose\n", "log_level"},
		{"metrics on the api port", "server:\n  port: 9090\n", "telemetry.metrics.port"},
		{"metrics off may share the api port", "server:\n  port: 9090\ntelemetry:\n  metrics:\n    enabled: false\n", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := loadWith(t, tc.yaml, map[string]string{"MCP_WATCH_DATABASE_URL": dbURL})
			if tc.wantErr == "" {
				require.NoError(t, err)
				return
			}
			require.Error(t, err)
			assert.Contains(t, err.Error(), tc.wantErr)
		})
	}
}

// Every key in Config must be settable as MCP_WATCH_<PATH>, including keys
// that have no default and are not in the file (the case AutomaticEnv misses).
func TestEveryConfigKeyIsSettableFromTheEnvironment(t *testing.T) {
	for _, key := range configKeys() {
		t.Run(key, func(t *testing.T) {
			isolate(t)
			name := envNames(key)[0]
			assert.Equal(t, "MCP_WATCH_"+strings.ToUpper(strings.ReplaceAll(key, ".", "_")), name)

			field := reflect.ValueOf(&Config{}).Elem()
			for _, part := range strings.Split(key, ".") {
				field = fieldByTag(field, part)
				require.True(t, field.IsValid(), "no field for %s", key)
			}
			var raw string
			var want any
			switch field.Kind() {
			case reflect.String:
				raw, want = "value-for-"+key, "value-for-"+key
			case reflect.Int:
				raw, want = "4242", 4242
			case reflect.Bool:
				raw, want = "true", true
			case reflect.Float64:
				raw, want = "0.25", 0.25
			case reflect.Int64:
				if field.Type() == reflect.TypeOf(time.Duration(0)) {
					raw, want = "7s", 7*time.Second
				} else {
					raw, want = "4242", int64(4242)
				}
			case reflect.Slice:
				raw, want = "a,b", []string{"a", "b"}
			default:
				t.Fatalf("%s has kind %s, add it to this test", key, field.Kind())
			}
			t.Setenv(name, raw)

			cfg, err := read()
			require.NoError(t, err)
			got := fieldByPath(reflect.ValueOf(cfg).Elem(), key)
			assert.Equal(t, want, got.Interface())
		})
	}
}

func fieldByTag(v reflect.Value, name string) reflect.Value {
	for i := 0; i < v.NumField(); i++ {
		if strings.Split(v.Type().Field(i).Tag.Get("mapstructure"), ",")[0] == name {
			return v.Field(i)
		}
	}
	return reflect.Value{}
}

func fieldByPath(v reflect.Value, key string) reflect.Value {
	for _, part := range strings.Split(key, ".") {
		v = fieldByTag(v, part)
	}
	return v
}

func TestEnvVarsListsEveryNameTheDaemonReads(t *testing.T) {
	names := EnvVars()
	assert.True(t, sort.StringsAreSorted(names))
	for _, want := range []string{
		"DATABASE_URL", "MCP_WATCH_DATABASE_URL", "REDIS_URL", "PORT", "MCP_WATCH_SERVER_PORT",
		"MCP_WATCH_SMTP_HOST", "MCP_WATCH_NOTIFICATIONS_EMAIL_SMTP_HOST", "MCP_WATCH_TELEMETRY_TRACING_ENDPOINT",
	} {
		assert.Contains(t, names, want)
	}
	for _, notAName := range []string{"API_SECRET_KEY", "LOG_LEVEL", "MCP_WATCH_MODE", "MCP_WATCH_METRICS_ENABLED", "MCP_WATCH_TRACING_ENABLED"} {
		assert.NotContains(t, names, notAName)
	}
}

func TestUnknownKeysFindsSettingsTheDaemonDoesNotRead(t *testing.T) {
	unknown, err := UnknownKeys([]byte(`
server:
  port: 8080
  bind: ":1"
notifications:
  email:
    enabled: true
    smtp_host: mail.example.com
    smtp:
      Host: mail.example.com
poller:
  interval: 5m
`))
	require.NoError(t, err)
	assert.Equal(t, []string{"notifications.email.smtp_host", "poller.interval", "server.bind"}, unknown)

	_, err = UnknownKeys([]byte("server: [unclosed"))
	assert.Error(t, err)
}

func TestTheExampleConfigHasNoUnknownKeys(t *testing.T) {
	data, err := os.ReadFile("../../config.example.yaml")
	require.NoError(t, err)
	unknown, err := UnknownKeys(data)
	require.NoError(t, err)
	assert.Empty(t, unknown)
}

// A path the operator named must exist and parse. Searching default locations
// may find nothing, but --config pointing nowhere is a mistake to report.
func TestAnExplicitConfigFileMustBeReadable(t *testing.T) {
	dir := isolate(t)
	t.Setenv("MCP_WATCH_DATABASE_URL", dbURL)

	SetConfigFile(filepath.Join(dir, "missing.yaml"))
	_, err := Load()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "missing.yaml")

	broken := filepath.Join(dir, "broken.yaml")
	require.NoError(t, os.WriteFile(broken, []byte("server: [unclosed"), 0o600))
	SetConfigFile(broken)
	_, err = Load()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "broken.yaml")
}
