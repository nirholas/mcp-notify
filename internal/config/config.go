// Package config handles application configuration loading and validation.
package config

import (
	"errors"
	"fmt"
	"net/mail"
	"os"
	"reflect"
	"sort"
	"strings"
	"time"

	"github.com/go-playground/validator/v10"
	"github.com/spf13/viper"
	"gopkg.in/yaml.v3"
)

var configFile string

// SetConfigFile sets the config file path (used by CLI)
func SetConfigFile(path string) {
	configFile = path
}

// Config holds the complete application configuration.
type Config struct {
	Server        ServerConfig        `mapstructure:"server" validate:"required"`
	Registry      RegistryConfig      `mapstructure:"registry" validate:"required"`
	Database      DatabaseConfig      `mapstructure:"database" validate:"required"`
	Redis         RedisConfig         `mapstructure:"redis"`
	Notifications NotificationsConfig `mapstructure:"notifications" validate:"required"`
	Telemetry     TelemetryConfig     `mapstructure:"telemetry"`
	LogLevel      string              `mapstructure:"log_level" validate:"oneof=debug info warn error"`
}

// ServerConfig holds HTTP server configuration.
type ServerConfig struct {
	Host string     `mapstructure:"host" validate:"required"`
	Port int        `mapstructure:"port" validate:"required,min=1,max=65535"`
	CORS CORSConfig `mapstructure:"cors"`
}

// CORSConfig holds CORS configuration.
type CORSConfig struct {
	Origins     []string `mapstructure:"origins"`
	Methods     []string `mapstructure:"methods"`
	Headers     []string `mapstructure:"headers"`
	Credentials bool     `mapstructure:"credentials"`
}

// RegistryConfig holds MCP Registry client configuration.
type RegistryConfig struct {
	URL           string        `mapstructure:"url" validate:"required,url"`
	PollInterval  time.Duration `mapstructure:"poll_interval" validate:"required,min=30s"`
	Timeout       time.Duration `mapstructure:"timeout" validate:"required,min=5s"`
	RetryAttempts int           `mapstructure:"retry_attempts" validate:"min=0,max=10"`
	RetryDelay    time.Duration `mapstructure:"retry_delay"`
	UserAgent     string        `mapstructure:"user_agent"`
}

// DatabaseConfig holds database configuration.
type DatabaseConfig struct {
	URL             string        `mapstructure:"url" validate:"required"`
	MaxConnections  int           `mapstructure:"max_connections" validate:"min=1,max=100"`
	MaxIdleConns    int           `mapstructure:"max_idle_conns" validate:"min=0"`
	ConnMaxLifetime time.Duration `mapstructure:"conn_max_lifetime"`
	ConnMaxIdleTime time.Duration `mapstructure:"conn_max_idle_time"`
}

// RedisConfig holds Redis configuration.
type RedisConfig struct {
	URL          string        `mapstructure:"url"`
	MaxRetries   int           `mapstructure:"max_retries"`
	DialTimeout  time.Duration `mapstructure:"dial_timeout"`
	ReadTimeout  time.Duration `mapstructure:"read_timeout"`
	WriteTimeout time.Duration `mapstructure:"write_timeout"`
	PoolSize     int           `mapstructure:"pool_size"`
}

// DeliveryConfig holds the retry and circuit breaker settings that apply to
// every channel type. A zero value means "use the default".
type DeliveryConfig struct {
	// MaxRetries is how many times a failed notification is sent again after
	// the first attempt before it is marked dead_letter. Default 5.
	MaxRetries int `mapstructure:"max_retries"`
	// RetryBaseDelay is the wait before the first retry. It doubles with each
	// further retry and is capped at one hour. Default 5s.
	RetryBaseDelay time.Duration `mapstructure:"retry_base_delay"`
	// CircuitThreshold is how many consecutive failures pause a channel.
	// Default 5.
	CircuitThreshold int `mapstructure:"circuit_threshold"`
	// CircuitTimeout is how long a paused channel waits before one probe
	// delivery is let through. Default 5m.
	CircuitTimeout time.Duration `mapstructure:"circuit_timeout"`
}

// NotificationsConfig holds notification channel configurations.
type NotificationsConfig struct {
	Discord DiscordConfig `mapstructure:"discord"`
	Slack   SlackConfig   `mapstructure:"slack"`
	Email   EmailConfig   `mapstructure:"email"`
	Webhook WebhookConfig `mapstructure:"webhook"`
	RSS     RSSConfig     `mapstructure:"rss"`

	// Delivery tunes how a failed notification is retried and when a failing
	// channel is paused.
	Delivery DeliveryConfig `mapstructure:"delivery"`

	// AllowPrivateTargets lets webhook, Slack, Discord and Teams channels and the
	// webhook test endpoint connect to loopback, private and link-local
	// addresses. Leave it off unless you notify services on your own network.
	AllowPrivateTargets bool `mapstructure:"allow_private_targets"`
}

// DiscordConfig holds Discord notification configuration.
type DiscordConfig struct {
	Enabled       bool          `mapstructure:"enabled"`
	RateLimit     string        `mapstructure:"rate_limit"` // e.g., "30/min"
	RetryAttempts int           `mapstructure:"retry_attempts"`
	RetryDelay    time.Duration `mapstructure:"retry_delay"`
}

// SlackConfig holds Slack notification configuration.
type SlackConfig struct {
	Enabled       bool          `mapstructure:"enabled"`
	RateLimit     string        `mapstructure:"rate_limit"`
	RetryAttempts int           `mapstructure:"retry_attempts"`
	RetryDelay    time.Duration `mapstructure:"retry_delay"`
}

// EmailConfig holds email notification configuration. Email is off until an
// operator turns it on; once enabled, SMTP host and sender are required (see
// validateEmail).
type EmailConfig struct {
	Enabled       bool          `mapstructure:"enabled"`
	SMTP          SMTPConfig    `mapstructure:"smtp"`
	RetryAttempts int           `mapstructure:"retry_attempts"`
	RetryDelay    time.Duration `mapstructure:"retry_delay"`
}

// SMTPConfig holds SMTP server configuration. Its settings are only checked
// when email is enabled, which is a property of the parent EmailConfig, so the
// rules live in validateEmail rather than in tags here.
type SMTPConfig struct {
	Host     string `mapstructure:"host"`
	Port     int    `mapstructure:"port"`
	Username string `mapstructure:"username"`
	Password string `mapstructure:"password"`
	From     string `mapstructure:"from"`
	TLS      bool   `mapstructure:"tls"`
}

// WebhookConfig holds generic webhook configuration.
type WebhookConfig struct {
	Enabled       bool          `mapstructure:"enabled"`
	Timeout       time.Duration `mapstructure:"timeout"`
	RetryAttempts int           `mapstructure:"retry_attempts"`
	RetryDelay    time.Duration `mapstructure:"retry_delay"`
	MaxBodySize   int64         `mapstructure:"max_body_size"` // Max response body size
}

// RSSConfig holds RSS/Atom feed configuration.
type RSSConfig struct {
	Enabled      bool   `mapstructure:"enabled"`
	ItemsPerFeed int    `mapstructure:"items_per_feed"`
	Title        string `mapstructure:"title"`
	Description  string `mapstructure:"description"`
	BaseURL      string `mapstructure:"base_url"`
}

// TelemetryConfig holds observability configuration.
type TelemetryConfig struct {
	Metrics MetricsConfig `mapstructure:"metrics"`
	Tracing TracingConfig `mapstructure:"tracing"`
}

// MetricsConfig holds Prometheus metrics configuration.
type MetricsConfig struct {
	Enabled bool `mapstructure:"enabled"`
	Port    int  `mapstructure:"port" validate:"min=1,max=65535"`
}

// TracingConfig holds distributed tracing configuration.
type TracingConfig struct {
	Enabled     bool    `mapstructure:"enabled"`
	Endpoint    string  `mapstructure:"endpoint"`
	ServiceName string  `mapstructure:"service_name"`
	SampleRate  float64 `mapstructure:"sample_rate" validate:"min=0,max=1"`
}

// envAliases are the extra variable names, besides the prefixed one derived
// from the key, that the daemon reads. Earlier names win. The unprefixed names
// are the ones platforms such as Railway and Heroku inject.
var envAliases = map[string][]string{
	"database.url":                      {"DATABASE_URL"},
	"redis.url":                         {"REDIS_URL"},
	"server.port":                       {"PORT"},
	"notifications.email.smtp.host":     {"MCP_WATCH_SMTP_HOST"},
	"notifications.email.smtp.port":     {"MCP_WATCH_SMTP_PORT"},
	"notifications.email.smtp.username": {"MCP_WATCH_SMTP_USERNAME"},
	"notifications.email.smtp.password": {"MCP_WATCH_SMTP_PASSWORD"},
	"notifications.email.smtp.from":     {"MCP_WATCH_SMTP_FROM"},
	"notifications.email.smtp.tls":      {"MCP_WATCH_SMTP_TLS"},
}

// envPrefix starts the variable name derived from every config key:
// notifications.email.smtp.host is MCP_WATCH_NOTIFICATIONS_EMAIL_SMTP_HOST.
const envPrefix = "MCP_WATCH_"

// configKeys lists the dotted path of every setting in Config.
func configKeys() []string {
	var keys []string
	var walk func(t reflect.Type, prefix string)
	walk = func(t reflect.Type, prefix string) {
		for i := 0; i < t.NumField(); i++ {
			name := strings.Split(t.Field(i).Tag.Get("mapstructure"), ",")[0]
			if name == "" || name == "-" {
				continue
			}
			path := prefix + name
			if t.Field(i).Type.Kind() == reflect.Struct {
				walk(t.Field(i).Type, path+".")
				continue
			}
			keys = append(keys, path)
		}
	}
	walk(reflect.TypeOf(Config{}), "")
	return keys
}

// envNames returns the variables that set a key, in priority order.
func envNames(key string) []string {
	full := envPrefix + strings.ToUpper(strings.NewReplacer(".", "_").Replace(key))
	return append([]string{full}, envAliases[key]...)
}

// EnvVars returns every environment variable the daemon reads for its
// configuration, sorted. Docs and sample files are checked against it so they
// cannot name a variable that does nothing.
func EnvVars() []string {
	seen := map[string]bool{}
	for _, key := range configKeys() {
		for _, name := range envNames(key) {
			seen[name] = true
		}
	}
	names := make([]string, 0, len(seen))
	for name := range seen {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// UnknownKeys parses YAML configuration and returns the dotted path of every
// key the daemon does not read (a misspelling, or a setting from another
// product), sorted.
func UnknownKeys(data []byte) ([]string, error) {
	var doc map[string]any
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return nil, fmt.Errorf("invalid YAML: %w", err)
	}
	known := map[string]bool{}
	for _, key := range configKeys() {
		known[key] = true
	}
	var unknown []string
	var walk func(node map[string]any, prefix string)
	walk = func(node map[string]any, prefix string) {
		for key, value := range node {
			path := prefix + strings.ToLower(key)
			if child, ok := value.(map[string]any); ok {
				walk(child, path+".")
				continue
			}
			if !known[path] {
				unknown = append(unknown, path)
			}
		}
	}
	walk(doc, "")
	sort.Strings(unknown)
	return unknown, nil
}

// Load loads configuration from file and environment variables, then checks
// it. A variable beats the file, which beats the default.
func Load() (*Config, error) {
	cfg, err := read()
	if err != nil {
		return nil, err
	}
	if err := validateConfig(cfg); err != nil {
		return nil, err
	}
	return cfg, nil
}

// read assembles the configuration from defaults, the file and the
// environment without validating it.
func read() (*Config, error) {
	v := viper.New()

	// Set defaults
	setDefaults(v)

	// Config file handling
	if configFile != "" {
		v.SetConfigFile(configFile)
	} else {
		v.SetConfigName("config")
		v.SetConfigType("yaml")
		v.AddConfigPath(".")
		v.AddConfigPath("/app/")
		v.AddConfigPath("/etc/mcp-notify/")
		v.AddConfigPath("$HOME/.mcp-notify/")
	}

	// Every key is bound to its variables explicitly. AutomaticEnv alone only
	// sees keys that have a default or appear in the file, so a setting such as
	// the SMTP host could not be supplied from the environment.
	for _, key := range configKeys() {
		if err := v.BindEnv(append([]string{key}, envNames(key)...)...); err != nil {
			return nil, fmt.Errorf("failed to bind %s to the environment: %w", key, err)
		}
	}

	// Read the config file. Finding none in the default locations is fine, but
	// a file that exists and cannot be parsed, or a path the operator named that
	// cannot be read, stops the daemon instead of silently running on defaults.
	if err := v.ReadInConfig(); err != nil {
		var notFound viper.ConfigFileNotFoundError
		if configFile != "" || !errors.As(err, &notFound) {
			return nil, fmt.Errorf("failed to read config file %s: %w", firstNonEmpty(configFile, v.ConfigFileUsed(), "config.yaml"), err)
		}
	} else if used := v.ConfigFileUsed(); used != "" {
		warnUnknownKeys(used)
	}

	// Unmarshal config
	var cfg Config
	if err := v.Unmarshal(&cfg); err != nil {
		return nil, fmt.Errorf("failed to unmarshal config: %w", err)
	}

	return &cfg, nil
}

// warnUnknownKeys tells the operator about settings in their file that the
// daemon ignores, which is how a misspelled key otherwise goes unnoticed.
func warnUnknownKeys(path string) {
	data, err := os.ReadFile(path)
	if err != nil {
		return
	}
	unknown, err := UnknownKeys(data)
	if err != nil || len(unknown) == 0 {
		return
	}
	fmt.Fprintf(os.Stderr, "Warning: %s sets keys the daemon does not read and ignores them: %s\n",
		path, strings.Join(unknown, ", "))
}

// validateConfig checks the loaded configuration and describes every problem
// in terms of the config key and the variable that sets it.
func validateConfig(cfg *Config) error {
	validate := validator.New()
	validate.RegisterTagNameFunc(func(f reflect.StructField) string {
		name := strings.Split(f.Tag.Get("mapstructure"), ",")[0]
		if name == "" {
			return f.Name
		}
		return name
	})
	validate.RegisterStructValidation(validateEmail, EmailConfig{})
	validate.RegisterStructValidation(validateTelemetry, Config{})

	err := validate.Struct(cfg)
	if err == nil {
		return nil
	}
	verrs, ok := err.(validator.ValidationErrors)
	if !ok {
		return fmt.Errorf("config validation failed: %w", err)
	}
	problems := make([]string, 0, len(verrs))
	for _, fe := range verrs {
		problems = append(problems, describe(fe))
	}
	return fmt.Errorf("config validation failed: %s", strings.Join(problems, "; "))
}

// validateEmail applies the SMTP rules only when email is enabled. The rules
// cannot be tags on SMTPConfig because Enabled belongs to its parent.
func validateEmail(sl validator.StructLevel) {
	email := sl.Current().Interface().(EmailConfig)
	if !email.Enabled {
		return
	}
	smtp := email.SMTP
	if smtp.Host == "" {
		sl.ReportError(smtp.Host, "smtp.host", "SMTP.Host", "required_if_enabled", "")
	}
	if smtp.Port < 1 || smtp.Port > 65535 {
		sl.ReportError(smtp.Port, "smtp.port", "SMTP.Port", "port", "")
	}
	if smtp.From == "" {
		sl.ReportError(smtp.From, "smtp.from", "SMTP.From", "required_if_enabled", "")
	} else if _, err := mail.ParseAddress(smtp.From); err != nil {
		sl.ReportError(smtp.From, "smtp.from", "SMTP.From", "address", "")
	}
}

// validateTelemetry checks the telemetry settings that depend on each other or
// on the server.
func validateTelemetry(sl validator.StructLevel) {
	cfg := sl.Current().Interface().(Config)
	if cfg.Telemetry.Tracing.Enabled && cfg.Telemetry.Tracing.Endpoint == "" {
		sl.ReportError(cfg.Telemetry.Tracing.Endpoint, "telemetry.tracing.endpoint", "Telemetry.Tracing.Endpoint", "required_if_enabled", "")
	}
	if cfg.Telemetry.Metrics.Enabled && cfg.Telemetry.Metrics.Port == cfg.Server.Port {
		sl.ReportError(cfg.Telemetry.Metrics.Port, "telemetry.metrics.port", "Telemetry.Metrics.Port", "distinct_from_server_port", "")
	}
}

// describe turns a validation failure into a sentence an operator can act on.
func describe(fe validator.FieldError) string {
	key := strings.TrimPrefix(fe.Namespace(), "Config.")
	switch fe.Tag() {
	case "required":
		return fmt.Sprintf("%s is required (set it in the config file or with %s)", key, strings.Join(envNames(key), " or "))
	case "required_if_enabled":
		owner := key[:strings.LastIndex(key, ".")]
		if strings.HasPrefix(key, "notifications.email.") {
			owner = "notifications.email"
		}
		return fmt.Sprintf("%s is required while %s.enabled is true (set it with %s, or disable it)", key, owner, strings.Join(envNames(key), " or "))
	case "address":
		return fmt.Sprintf("%s must be an email address such as notify@example.com or Name <notify@example.com>", key)
	case "port":
		return fmt.Sprintf("%s must be a port from 1 to 65535", key)
	case "distinct_from_server_port":
		return fmt.Sprintf("%s must differ from server.port while metrics are enabled, because both listen on this host", key)
	case "oneof":
		return fmt.Sprintf("%s must be one of: %s", key, fe.Param())
	}
	return fmt.Sprintf("%s must satisfy %s=%s", key, fe.Tag(), fe.Param())
}

func setDefaults(v *viper.Viper) {
	// Server defaults
	v.SetDefault("server.host", "0.0.0.0")
	v.SetDefault("server.port", 8080)
	v.SetDefault("server.cors.origins", []string{"*"})
	v.SetDefault("server.cors.methods", []string{"GET", "POST", "PUT", "DELETE", "OPTIONS"})
	v.SetDefault("server.cors.headers", []string{"*"})

	// Registry defaults
	v.SetDefault("registry.url", "https://registry.modelcontextprotocol.io")
	v.SetDefault("registry.poll_interval", "5m")
	v.SetDefault("registry.timeout", "30s")
	v.SetDefault("registry.retry_attempts", 3)
	v.SetDefault("registry.retry_delay", "5s")
	v.SetDefault("registry.user_agent", "MCP-Notify/1.0")

	// Database defaults
	v.SetDefault("database.max_connections", 25)
	v.SetDefault("database.max_idle_conns", 5)
	v.SetDefault("database.conn_max_lifetime", "1h")
	v.SetDefault("database.conn_max_idle_time", "30m")

	// Redis defaults
	v.SetDefault("redis.max_retries", 3)
	v.SetDefault("redis.dial_timeout", "5s")
	v.SetDefault("redis.read_timeout", "3s")
	v.SetDefault("redis.write_timeout", "3s")
	v.SetDefault("redis.pool_size", 10)

	// Notification defaults
	v.SetDefault("notifications.discord.enabled", true)
	v.SetDefault("notifications.discord.rate_limit", "30/min")
	v.SetDefault("notifications.discord.retry_attempts", 3)
	v.SetDefault("notifications.discord.retry_delay", "1s")

	v.SetDefault("notifications.slack.enabled", true)
	v.SetDefault("notifications.slack.rate_limit", "30/min")
	v.SetDefault("notifications.slack.retry_attempts", 3)
	v.SetDefault("notifications.slack.retry_delay", "1s")

	v.SetDefault("notifications.email.enabled", false)
	v.SetDefault("notifications.email.retry_attempts", 3)
	v.SetDefault("notifications.email.retry_delay", "5s")
	v.SetDefault("notifications.email.smtp.port", 587)
	v.SetDefault("notifications.email.smtp.tls", true)

	v.SetDefault("notifications.webhook.enabled", true)
	v.SetDefault("notifications.webhook.timeout", "10s")
	v.SetDefault("notifications.webhook.retry_attempts", 3)
	v.SetDefault("notifications.webhook.retry_delay", "2s")
	v.SetDefault("notifications.webhook.max_body_size", 1048576) // 1MB

	v.SetDefault("notifications.allow_private_targets", false)

	v.SetDefault("notifications.delivery.max_retries", 5)
	v.SetDefault("notifications.delivery.retry_base_delay", "5s")
	v.SetDefault("notifications.delivery.circuit_threshold", 5)
	v.SetDefault("notifications.delivery.circuit_timeout", "5m")

	v.SetDefault("notifications.rss.enabled", true)
	v.SetDefault("notifications.rss.items_per_feed", 100)
	v.SetDefault("notifications.rss.title", "MCP Registry Changes")
	v.SetDefault("notifications.rss.description", "Recent changes in the MCP Registry")

	// Telemetry defaults
	v.SetDefault("telemetry.metrics.enabled", true)
	v.SetDefault("telemetry.metrics.port", 9090)
	v.SetDefault("telemetry.tracing.enabled", false)
	v.SetDefault("telemetry.tracing.service_name", "mcp-notify")
	v.SetDefault("telemetry.tracing.sample_rate", 0.1)

	// Log level default
	v.SetDefault("log_level", "info")
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}
