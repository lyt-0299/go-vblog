package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestConfigValidate(t *testing.T) {
	tests := []struct {
		name    string
		change  func(*Config)
		wantErr bool
	}{
		{name: "valid", change: func(*Config) {}},
		{name: "unknown environment", change: func(c *Config) { c.App.Env = "production" }, wantErr: true},
		{name: "bad timeout", change: func(c *Config) { c.HTTP.ReadTimeout = "soon" }, wantErr: true},
		{name: "bad trusted proxy", change: func(c *Config) { c.HTTP.TrustedProxyCIDRs = []string{"not-a-cidr"} }, wantErr: true},
		{name: "idle exceeds open", change: func(c *Config) { c.Database.MaxIdleConns = c.Database.MaxOpenConns + 1 }, wantErr: true},
		{name: "missing dsn", change: func(c *Config) { c.Database.DSN = "" }, wantErr: true},
		{name: "startup auto migrate", change: func(c *Config) { c.Database.AutoMigrate = true }, wantErr: true},
		{name: "bad pipeline url", change: func(c *Config) { c.Pipeline.BaseURL = "localhost:8090" }, wantErr: true},
		{name: "pipeline credentials", change: func(c *Config) { c.Pipeline.BaseURL = "http://user:secret@localhost:8090" }, wantErr: true},
		{name: "bad pipeline timeout", change: func(c *Config) { c.Pipeline.Timeout = "forever" }, wantErr: true},
		{name: "bad prometheus url", change: func(c *Config) { c.Observability.PrometheusURL = "localhost:9090" }, wantErr: true},
		{name: "prometheus credentials", change: func(c *Config) { c.Observability.PrometheusURL = "http://user:secret@localhost:9090" }, wantErr: true},
		{name: "bad prometheus timeout", change: func(c *Config) { c.Observability.QueryTimeout = "eventually" }, wantErr: true},
		{name: "diagnostics enabled", change: func(c *Config) {
			c.Diagnostics.Addr = "127.0.0.1:6060"
			c.Diagnostics.Token = "stage17-diagnostics-token"
		}},
		{name: "diagnostics address only", change: func(c *Config) { c.Diagnostics.Addr = "127.0.0.1:6060" }, wantErr: true},
		{name: "diagnostics token only", change: func(c *Config) { c.Diagnostics.Token = "stage17-diagnostics-token" }, wantErr: true},
		{name: "diagnostics short token", change: func(c *Config) {
			c.Diagnostics.Addr = "127.0.0.1:6060"
			c.Diagnostics.Token = "short"
		}, wantErr: true},
		{name: "diagnostics whitespace token", change: func(c *Config) {
			c.Diagnostics.Addr = "127.0.0.1:6060"
			c.Diagnostics.Token = "stage17 token with spaces"
		}, wantErr: true},
		{name: "bad diagnostics address", change: func(c *Config) {
			c.Diagnostics.Addr = "http://localhost:6060"
			c.Diagnostics.Token = "stage17-diagnostics-token"
		}, wantErr: true},
		{name: "diagnostics overlaps public wildcard", change: func(c *Config) {
			c.Diagnostics.Addr = "127.0.0.1:8081"
			c.Diagnostics.Token = "stage17-diagnostics-token"
		}, wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg := defaultConfig()
			tt.change(&cfg)
			if err := cfg.Validate(); (err != nil) != tt.wantErr {
				t.Fatalf("Validate() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestLoadRejectsUnknownFieldsAndMultipleJSONValues(t *testing.T) {
	for _, data := range []string{
		`{"database":{"auto_migarte":false}}`,
		`{} {}`,
	} {
		path := filepath.Join(t.TempDir(), "config.json")
		if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := Load(path); err == nil {
			t.Fatalf("expected strict decode failure for %q", data)
		}
	}
}

func TestApplyEnvControlsDiagnosticsWithoutConfigFileSecret(t *testing.T) {
	t.Setenv("BOOK_API_DIAGNOSTICS_ADDR", "127.0.0.1:6060")
	t.Setenv("BOOK_API_DIAGNOSTICS_TOKEN", "stage17-diagnostics-token")
	cfg := defaultConfig()
	applyEnv(&cfg)
	if cfg.Diagnostics.Addr != "127.0.0.1:6060" || cfg.Diagnostics.Token != "stage17-diagnostics-token" {
		t.Fatalf("diagnostics config=%+v", cfg.Diagnostics)
	}
}

func TestDiagnosticsTokenCannotBeLoadedFromJSON(t *testing.T) {
	var cfg Config
	if err := json.Unmarshal([]byte(`{"diagnostics":{"addr":"127.0.0.1:6060","token":"committed-secret"}}`), &cfg); err != nil {
		t.Fatal(err)
	}
	if cfg.Diagnostics.Token != "" {
		t.Fatalf("diagnostics token was loaded from JSON: %q", cfg.Diagnostics.Token)
	}
}
