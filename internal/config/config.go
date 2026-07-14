package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"net/url"
	"os"
	"strings"
	"time"
	"unicode"
)

type Config struct {
	// App 是应用自身信息，比如服务名、运行环境。
	App AppConfig `json:"app"`
	// HTTP 是 HTTP 服务配置，比如监听端口和超时时间。
	HTTP HTTPConfig `json:"http"`
	// Log 是日志配置，比如日志级别和输出格式。
	Log LogConfig `json:"log"`
	// Database 是数据库配置，比如 MySQL DSN 和连接池参数。
	Database DatabaseConfig `json:"database"`
	// Pipeline 是执行控制面的地址和单次调用预算。
	Pipeline PipelineConfig `json:"pipeline"`
	// Observability 是 Prometheus 查询地址和单面板调用预算。
	Observability ObservabilityConfig `json:"observability"`
	// Diagnostics 是默认关闭、与业务端口隔离的 pprof 监听配置。
	Diagnostics DiagnosticsConfig `json:"diagnostics"`
}

type AppConfig struct {
	Name string `json:"name"`
	Env  string `json:"env"`
}

type HTTPConfig struct {
	Addr              string   `json:"addr"`
	ReadTimeout       string   `json:"read_timeout"`
	WriteTimeout      string   `json:"write_timeout"`
	IdleTimeout       string   `json:"idle_timeout"`
	TrustedProxyCIDRs []string `json:"trusted_proxy_cidrs"`
}

type LogConfig struct {
	Level  string `json:"level"`
	Format string `json:"format"`
}

type DatabaseConfig struct {
	Driver          string `json:"driver"`
	DSN             string `json:"dsn"`
	AutoMigrate     bool   `json:"auto_migrate"`
	MaxOpenConns    int    `json:"max_open_conns"`
	MaxIdleConns    int    `json:"max_idle_conns"`
	ConnMaxLifetime string `json:"conn_max_lifetime"`
	ConnMaxIdleTime string `json:"conn_max_idle_time"`
}

type PipelineConfig struct {
	BaseURL string `json:"base_url"`
	Timeout string `json:"timeout"`
}

type ObservabilityConfig struct {
	PrometheusURL string `json:"prometheus_url"`
	QueryTimeout  string `json:"query_timeout"`
}

type DiagnosticsConfig struct {
	Addr string `json:"addr"`
	// Token 只允许从环境变量/Secret 注入，配置文件中的同名字段会被忽略。
	Token string `json:"-"`
}

func Load(path string) (Config, error) {
	// 先拿一份默认配置。
	// 如果 config.json 少写某些字段，就用默认值兜底。
	cfg := defaultConfig()

	// 读取配置文件内容。这里的 path 默认是 configs/config.json。
	data, err := os.ReadFile(path)
	if err != nil {
		return Config{}, fmt.Errorf("read config %s: %w", path, err)
	}

	// 配置是启动合同：字段拼错不能被静默忽略，否则 Doctor 会基于默认值产生假阳性。
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&cfg); err != nil {
		return Config{}, fmt.Errorf("decode config %s: %w", path, err)
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return Config{}, fmt.Errorf("decode config %s: multiple JSON values", path)
	}

	// 最后用环境变量覆盖配置文件，方便临时改端口、数据库地址、日志级别。
	applyEnv(&cfg)
	if err := cfg.Validate(); err != nil {
		return Config{}, fmt.Errorf("validate config %s: %w", path, err)
	}
	return cfg, nil
}

// Validate 在进程连接数据库、监听端口前检查配置，避免错误配置运行到一半才暴露。
func (c Config) Validate() error {
	if strings.TrimSpace(c.App.Name) == "" {
		return fmt.Errorf("app.name is required")
	}
	switch c.App.Env {
	case "dev", "test", "prod":
	default:
		return fmt.Errorf("app.env must be one of dev, test, prod")
	}
	httpAddr, err := net.ResolveTCPAddr("tcp", c.HTTP.Addr)
	if err != nil {
		return fmt.Errorf("http.addr is invalid: %w", err)
	}
	if err := c.Diagnostics.validate(httpAddr); err != nil {
		return err
	}
	if _, err := c.HTTP.TrustedProxyPrefixes(); err != nil {
		return err
	}
	for name, value := range map[string]string{
		"http.read_timeout": c.HTTP.ReadTimeout, "http.write_timeout": c.HTTP.WriteTimeout,
		"http.idle_timeout": c.HTTP.IdleTimeout, "database.conn_max_lifetime": c.Database.ConnMaxLifetime,
		"database.conn_max_idle_time": c.Database.ConnMaxIdleTime, "pipeline.timeout": c.Pipeline.Timeout,
		"observability.query_timeout": c.Observability.QueryTimeout,
	} {
		duration, err := time.ParseDuration(value)
		if err != nil || duration <= 0 {
			return fmt.Errorf("%s must be a positive duration", name)
		}
	}
	if c.Log.Format != "json" && c.Log.Format != "text" {
		return fmt.Errorf("log.format must be json or text")
	}
	if c.Database.Driver != "mysql" {
		return fmt.Errorf("database.driver must be mysql")
	}
	if strings.TrimSpace(c.Database.DSN) == "" {
		return fmt.Errorf("database.dsn is required")
	}
	if c.Database.AutoMigrate {
		return fmt.Errorf("database.auto_migrate must be false; run `vblog server migrate` as a separate deployment step")
	}
	if c.Database.MaxOpenConns <= 0 || c.Database.MaxIdleConns < 0 {
		return fmt.Errorf("database connection limits are invalid")
	}
	if c.Database.MaxIdleConns > c.Database.MaxOpenConns {
		return fmt.Errorf("database.max_idle_conns cannot exceed max_open_conns")
	}
	pipelineURL, err := url.Parse(strings.TrimSpace(c.Pipeline.BaseURL))
	if err != nil || (pipelineURL.Scheme != "http" && pipelineURL.Scheme != "https") || pipelineURL.Host == "" {
		return fmt.Errorf("pipeline.base_url must be an absolute http or https URL")
	}
	if pipelineURL.User != nil {
		return fmt.Errorf("pipeline.base_url must not contain credentials")
	}
	prometheusURL, err := url.Parse(strings.TrimSpace(c.Observability.PrometheusURL))
	if err != nil || (prometheusURL.Scheme != "http" && prometheusURL.Scheme != "https") || prometheusURL.Host == "" {
		return fmt.Errorf("observability.prometheus_url must be an absolute http or https URL")
	}
	if prometheusURL.User != nil {
		return fmt.Errorf("observability.prometheus_url must not contain credentials")
	}
	return nil
}

func defaultConfig() Config {
	return Config{
		App: AppConfig{
			Name: "vblog-stage1-book-api",
			Env:  "dev",
		},
		HTTP: HTTPConfig{
			Addr:         ":8081",
			ReadTimeout:  "5s",
			WriteTimeout: "10s",
			IdleTimeout:  "60s",
		},
		Log: LogConfig{
			Level:  "info",
			Format: "json",
		},
		Database: DatabaseConfig{
			Driver:          "mysql",
			DSN:             "book_api:change-me@tcp(127.0.0.1:3306)/vblog_stage1_book_api?charset=utf8mb4&parseTime=True&loc=Local",
			AutoMigrate:     false,
			MaxOpenConns:    25,
			MaxIdleConns:    10,
			ConnMaxLifetime: "30m",
			ConnMaxIdleTime: "10m",
		},
		Pipeline: PipelineConfig{
			BaseURL: "http://127.0.0.1:8090",
			Timeout: "5s",
		},
		Observability: ObservabilityConfig{
			PrometheusURL: "http://127.0.0.1:9090",
			QueryTimeout:  "3s",
		},
		Diagnostics: DiagnosticsConfig{},
	}
}

func applyEnv(target *Config) {
	// 临时覆盖 HTTP 监听地址，例如 BOOK_API_HTTP_ADDR=:8082。
	if value := os.Getenv("BOOK_API_HTTP_ADDR"); value != "" {
		target.HTTP.Addr = value
	}
	if value, ok := os.LookupEnv("BOOK_API_TRUSTED_PROXY_CIDRS"); ok {
		target.HTTP.TrustedProxyCIDRs = splitNonEmpty(value)
	}
	// 临时覆盖 MySQL 连接字符串，适合不同机器或服务器环境。
	if value := os.Getenv("BOOK_API_DB_DSN"); value != "" {
		target.Database.DSN = value
	}
	// 临时覆盖日志级别，例如 debug、info、warn、error。
	if value := os.Getenv("BOOK_API_LOG_LEVEL"); value != "" {
		target.Log.Level = value
	}
	if value := os.Getenv("BOOK_API_PIPELINE_BASE_URL"); value != "" {
		target.Pipeline.BaseURL = value
	}
	if value := os.Getenv("BOOK_API_PIPELINE_TIMEOUT"); value != "" {
		target.Pipeline.Timeout = value
	}
	if value := os.Getenv("BOOK_API_PROMETHEUS_URL"); value != "" {
		target.Observability.PrometheusURL = value
	}
	if value := os.Getenv("BOOK_API_PROMETHEUS_QUERY_TIMEOUT"); value != "" {
		target.Observability.QueryTimeout = value
	}
	if value, ok := os.LookupEnv("BOOK_API_DIAGNOSTICS_ADDR"); ok {
		target.Diagnostics.Addr = value
	}
	if value, ok := os.LookupEnv("BOOK_API_DIAGNOSTICS_TOKEN"); ok {
		target.Diagnostics.Token = value
	}
}

func (c DiagnosticsConfig) Enabled() bool {
	return strings.TrimSpace(c.Addr) != "" && c.Token != ""
}

func (c DiagnosticsConfig) validate(httpAddr *net.TCPAddr) error {
	addrSet := strings.TrimSpace(c.Addr) != ""
	tokenSet := c.Token != ""
	if addrSet != tokenSet {
		return fmt.Errorf("diagnostics.addr and BOOK_API_DIAGNOSTICS_TOKEN must be configured together")
	}
	if !addrSet {
		return nil
	}
	if len(c.Token) < 16 {
		return fmt.Errorf("BOOK_API_DIAGNOSTICS_TOKEN must contain at least 16 bytes")
	}
	if strings.IndexFunc(c.Token, unicode.IsSpace) >= 0 {
		return fmt.Errorf("BOOK_API_DIAGNOSTICS_TOKEN must not contain whitespace")
	}
	diagnosticsAddr, err := net.ResolveTCPAddr("tcp", c.Addr)
	if err != nil {
		return fmt.Errorf("diagnostics.addr is invalid: %w", err)
	}
	if tcpAddressesOverlap(httpAddr, diagnosticsAddr) {
		return fmt.Errorf("diagnostics.addr must not overlap http.addr")
	}
	return nil
}

func tcpAddressesOverlap(left, right *net.TCPAddr) bool {
	if left == nil || right == nil || left.Port != right.Port {
		return false
	}
	leftWildcard := len(left.IP) == 0 || left.IP.IsUnspecified()
	rightWildcard := len(right.IP) == 0 || right.IP.IsUnspecified()
	return leftWildcard || rightWildcard || left.IP.Equal(right.IP)
}

func (c HTTPConfig) TrustedProxyPrefixes() ([]netip.Prefix, error) {
	prefixes := make([]netip.Prefix, 0, len(c.TrustedProxyCIDRs))
	for _, value := range c.TrustedProxyCIDRs {
		value = strings.TrimSpace(value)
		prefix, err := netip.ParsePrefix(value)
		if err != nil {
			return nil, fmt.Errorf("http.trusted_proxy_cidrs contains %q: %w", value, err)
		}
		prefixes = append(prefixes, prefix.Masked())
	}
	return prefixes, nil
}

func splitNonEmpty(value string) []string {
	parts := strings.Split(value, ",")
	result := make([]string, 0, len(parts))
	for _, part := range parts {
		if part = strings.TrimSpace(part); part != "" {
			result = append(result, part)
		}
	}
	return result
}

func (c HTTPConfig) ReadTimeoutDuration() time.Duration {
	return parseDurationOrDefault(c.ReadTimeout, 5*time.Second)
}

func (c HTTPConfig) WriteTimeoutDuration() time.Duration {
	return parseDurationOrDefault(c.WriteTimeout, 10*time.Second)
}

func (c HTTPConfig) IdleTimeoutDuration() time.Duration {
	return parseDurationOrDefault(c.IdleTimeout, 60*time.Second)
}

func (c DatabaseConfig) ConnMaxLifetimeDuration() time.Duration {
	return parseDurationOrDefault(c.ConnMaxLifetime, 30*time.Minute)
}

func (c DatabaseConfig) ConnMaxIdleTimeDuration() time.Duration {
	return parseDurationOrDefault(c.ConnMaxIdleTime, 10*time.Minute)
}

func (c PipelineConfig) TimeoutDuration() time.Duration {
	return parseDurationOrDefault(c.Timeout, 5*time.Second)
}

func (c ObservabilityConfig) QueryTimeoutDuration() time.Duration {
	return parseDurationOrDefault(c.QueryTimeout, 3*time.Second)
}

func parseDurationOrDefault(value string, fallback time.Duration) time.Duration {
	duration, err := time.ParseDuration(value)
	if err != nil {
		return fallback
	}
	return duration
}
