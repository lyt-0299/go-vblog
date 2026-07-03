package config

import (
	"encoding/json"
	"fmt"
	"os"
	"time"
)

type Config struct {
	App      AppConfig      `json:"app"`
	HTTP     HTTPConfig     `json:"http"`
	Log      LogConfig      `json:"log"`
	Database DatabaseConfig `json:"database"`
}

type AppConfig struct {
	Name string `json:"name"`
	Env  string `json:"env"`
}

type HTTPConfig struct {
	Addr         string `json:"addr"`
	ReadTimeout  string `json:"read_timeout"`
	WriteTimeout string `json:"write_timeout"`
	IdleTimeout  string `json:"idle_timeout"`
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

func Load(path string) (Config, error) {
	cfg := defaultConfig()
	data, err := os.ReadFile(path)
	if err != nil {
		return Config{}, fmt.Errorf("read config %s: %w", path, err)
	}
	if err := json.Unmarshal(data, &cfg); err != nil {
		return Config{}, fmt.Errorf("decode config %s: %w", path, err)
	}
	applyEnv(&cfg)
	return cfg, nil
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
			DSN:             "book_api:book_api_123456@tcp(127.0.0.1:3306)/vblog_stage1_book_api?charset=utf8mb4&parseTime=True&loc=Local",
			AutoMigrate:     true,
			MaxOpenConns:    25,
			MaxIdleConns:    10,
			ConnMaxLifetime: "30m",
			ConnMaxIdleTime: "10m",
		},
	}
}

func applyEnv(cfg *Config) {
	if value := os.Getenv("BOOK_API_HTTP_ADDR"); value != "" {
		cfg.HTTP.Addr = value
	}
	if value := os.Getenv("BOOK_API_DB_DSN"); value != "" {
		cfg.Database.DSN = value
	}
	if value := os.Getenv("BOOK_API_LOG_LEVEL"); value != "" {
		cfg.Log.Level = value
	}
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

func parseDurationOrDefault(value string, fallback time.Duration) time.Duration {
	duration, err := time.ParseDuration(value)
	if err != nil {
		return fallback
	}
	return duration
}
