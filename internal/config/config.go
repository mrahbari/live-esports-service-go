package config

import (
	"fmt"
	"strings"
	"time"

	"github.com/go-playground/validator/v10"
	"github.com/spf13/viper"
)

type Config struct {
	Server   ServerConfig   `mapstructure:"server"   validate:"required"`
	DB       DBConfig       `mapstructure:"db"       validate:"required"`
	Abios    AbiosConfig    `mapstructure:"abios"    validate:"required"`
	Polling  PollingConfig  `mapstructure:"polling"`
	Ingestion IngestionConfig `mapstructure:"ingestion"`
	Telemetry TelemetryConfig `mapstructure:"telemetry"`
	RateLimit RateLimitConfig `mapstructure:"rate_limit"`
}

type ServerConfig struct {
	Port            int           `mapstructure:"port"             validate:"min=1,max=65535"`
	ShutdownTimeout time.Duration `mapstructure:"shutdown_timeout"`
}

type DBConfig struct {
	Host            string        `mapstructure:"host"              validate:"required"`
	Port            int           `mapstructure:"port"              validate:"min=1,max=65535"`
	Name            string        `mapstructure:"name"              validate:"required"`
	User            string        `mapstructure:"user"              validate:"required"`
	Password        string        `mapstructure:"password"`
	MaxConns        int32         `mapstructure:"max_conns"`
	MinConns        int32         `mapstructure:"min_conns"`
	MaxConnLifetime time.Duration `mapstructure:"max_conn_lifetime"`
	MaxConnIdle     time.Duration `mapstructure:"max_conn_idle"`
	ConnectTimeout  time.Duration `mapstructure:"connect_timeout"`
	LeaderLockID    int64         `mapstructure:"leader_lock_id"`
}

func (d DBConfig) DSN() string {
	return fmt.Sprintf(
		"host=%s port=%d dbname=%s user=%s password=%s sslmode=disable connect_timeout=%d",
		d.Host, d.Port, d.Name, d.User, d.Password,
		int(d.ConnectTimeout.Seconds()),
	)
}

type AbiosConfig struct {
	BaseURL           string        `mapstructure:"base_url"            validate:"required,url"`
	APIKey            string        `mapstructure:"api_key"`
	AuthHeaderName    string        `mapstructure:"auth_header_name"`
	AuthHeaderFormat  string        `mapstructure:"auth_header_format"`
	SeriesPath        string        `mapstructure:"series_path"`
	RostersPath       string        `mapstructure:"rosters_path"`
	TeamsPath         string        `mapstructure:"teams_path"`
	PlayersPath       string        `mapstructure:"players_path"`
	LiveQuery         string        `mapstructure:"live_query"`
	UpcomingQuery     string        `mapstructure:"upcoming_query"`
	BatchSize         int           `mapstructure:"batch_size"          validate:"min=1,max=100"`
	MaxSeriesPages    int           `mapstructure:"max_series_pages"    validate:"min=1"`
	ConnectTimeout    time.Duration `mapstructure:"connect_timeout"`
	ReadTimeout       time.Duration `mapstructure:"read_timeout"`
	MaxRetries        int           `mapstructure:"max_retries"`
	RetryBaseDelay    time.Duration `mapstructure:"retry_base_delay"`
	LogUpstreamPayload bool         `mapstructure:"log_upstream_payload"`
	MockEnabled       bool          `mapstructure:"mock_enabled"`
	MockFilePath      string        `mapstructure:"mock_file_path"`
}

type PollingConfig struct {
	Enabled              bool          `mapstructure:"enabled"`
	LiveInterval         time.Duration `mapstructure:"live_interval"`
	UpcomingInterval     time.Duration `mapstructure:"upcoming_interval"`
	MaxUpcomingPages     int           `mapstructure:"max_upcoming_pages"`
	EndedThresholdCycles int           `mapstructure:"ended_threshold_cycles"`
	MaxConcurrentCalls   int           `mapstructure:"max_concurrent_calls"`
	LeaderCheckInterval  time.Duration `mapstructure:"leader_check_interval"`
}

type IngestionConfig struct {
	WindowDays int `mapstructure:"window_days"`
}

type TelemetryConfig struct {
	OTLPEndpoint    string `mapstructure:"otlp_endpoint"`
	ServiceName     string `mapstructure:"service_name"`
	ServiceVersion  string `mapstructure:"service_version"`
	MetricsEnabled  bool   `mapstructure:"metrics_enabled"`
	TracingEnabled  bool   `mapstructure:"tracing_enabled"`
}

type RateLimitConfig struct {
	PerIPRequestsPerMinute int `mapstructure:"per_ip_requests_per_minute"`
	PerIPBurst             int `mapstructure:"per_ip_burst"`
}

func Load() (*Config, error) {
	v := viper.New()

	setDefaults(v)

	// Config file (optional — env vars take precedence)
	v.SetConfigName("config")
	v.SetConfigType("yaml")
	v.AddConfigPath(".")
	v.AddConfigPath("/etc/live-esports")
	_ = v.ReadInConfig() // not fatal if no file

	// 12-factor: env vars override everything
	v.SetEnvPrefix("")
	v.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))
	v.AutomaticEnv()

	// Explicit env bindings for common overrides
	bindEnvs(v)

	var cfg Config
	if err := v.Unmarshal(&cfg); err != nil {
		return nil, fmt.Errorf("unmarshal config: %w", err)
	}

	if err := validate(&cfg); err != nil {
		return nil, fmt.Errorf("config validation: %w", err)
	}

	return &cfg, nil
}

func setDefaults(v *viper.Viper) {
	v.SetDefault("server.port", 8080)
	v.SetDefault("server.shutdown_timeout", "15s")

	v.SetDefault("db.host", "localhost")
	v.SetDefault("db.port", 5432)
	v.SetDefault("db.name", "esports")
	v.SetDefault("db.user", "esports")
	v.SetDefault("db.max_conns", 20)
	v.SetDefault("db.min_conns", 2)
	v.SetDefault("db.max_conn_lifetime", "30m")
	v.SetDefault("db.max_conn_idle", "10m")
	v.SetDefault("db.connect_timeout", "5s")
	v.SetDefault("db.leader_lock_id", 42)

	v.SetDefault("abios.base_url", "https://atlas.abiosgaming.com")
	v.SetDefault("abios.auth_header_name", "Abios-Secret")
	v.SetDefault("abios.auth_header_format", "{token}")
	v.SetDefault("abios.series_path", "/v3/series")
	v.SetDefault("abios.rosters_path", "/v3/rosters")
	v.SetDefault("abios.teams_path", "/v3/teams")
	v.SetDefault("abios.players_path", "/v3/players")
	v.SetDefault("abios.live_query", "filter=lifecycle<={live,ongoing}")
	v.SetDefault("abios.upcoming_query", "filter=lifecycle<=upcoming&ordering=start-asc")
	v.SetDefault("abios.batch_size", 50)
	v.SetDefault("abios.max_series_pages", 25)
	v.SetDefault("abios.connect_timeout", "3s")
	v.SetDefault("abios.read_timeout", "8s")
	v.SetDefault("abios.max_retries", 3)
	v.SetDefault("abios.retry_base_delay", "200ms")
	v.SetDefault("abios.mock_enabled", false)

	v.SetDefault("polling.enabled", true)
	v.SetDefault("polling.live_interval", "3s")
	v.SetDefault("polling.upcoming_interval", "15s")
	v.SetDefault("polling.max_upcoming_pages", 5)
	v.SetDefault("polling.ended_threshold_cycles", 3)
	v.SetDefault("polling.max_concurrent_calls", 4)
	v.SetDefault("polling.leader_check_interval", "5s")

	v.SetDefault("ingestion.window_days", 25)

	v.SetDefault("telemetry.service_name", "live-esports-go")
	v.SetDefault("telemetry.service_version", "1.0.0")
	v.SetDefault("telemetry.metrics_enabled", true)
	v.SetDefault("telemetry.tracing_enabled", false)

	v.SetDefault("rate_limit.per_ip_requests_per_minute", 120)
	v.SetDefault("rate_limit.per_ip_burst", 120)
}

func bindEnvs(v *viper.Viper) {
	// Each slice lists env var names in priority order (first non-empty wins).
	multiBindings := map[string][]string{
		"db.host":     {"DB_HOST", "POSTGRES_HOST"},
		"db.port":     {"DB_PORT", "POSTGRES_PORT"},
		"db.name":     {"DB_NAME", "POSTGRES_DB"},
		"db.user":     {"DB_USER", "POSTGRES_USER"},
		"db.password": {"DB_PASSWORD", "POSTGRES_PASSWORD"},
		"server.port": {"SERVER_PORT", "PORT"},
		"polling.live_interval":     {"APP_POLLING_LIVE_INTERVAL_MS"},
		"polling.upcoming_interval": {"APP_POLLING_UPCOMING_INTERVAL_MS"},
		"abios.base_url":            {"ABIOS_BASE_URL"},
		"abios.api_key":             {"ABIOS_API_KEY"},
		"abios.mock_enabled":        {"ABIOS_MOCK_ENABLED"},
		"telemetry.otlp_endpoint":   {"OTEL_EXPORTER_OTLP_ENDPOINT"},
	}
	for key, envs := range multiBindings {
		_ = v.BindEnv(append([]string{key}, envs...)...)
	}
}

func validate(cfg *Config) error {
	vld := validator.New()
	if err := vld.Struct(cfg); err != nil {
		return err
	}
	if !cfg.Abios.MockEnabled && strings.TrimSpace(cfg.Abios.APIKey) == "" {
		return fmt.Errorf("ABIOS_API_KEY must be set when mock mode is disabled")
	}
	return nil
}
