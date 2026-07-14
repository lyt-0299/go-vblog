package config

import "testing"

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
		{name: "bad pipeline url", change: func(c *Config) { c.Pipeline.BaseURL = "localhost:8090" }, wantErr: true},
		{name: "pipeline credentials", change: func(c *Config) { c.Pipeline.BaseURL = "http://user:secret@localhost:8090" }, wantErr: true},
		{name: "bad pipeline timeout", change: func(c *Config) { c.Pipeline.Timeout = "forever" }, wantErr: true},
		{name: "bad prometheus url", change: func(c *Config) { c.Observability.PrometheusURL = "localhost:9090" }, wantErr: true},
		{name: "prometheus credentials", change: func(c *Config) { c.Observability.PrometheusURL = "http://user:secret@localhost:9090" }, wantErr: true},
		{name: "bad prometheus timeout", change: func(c *Config) { c.Observability.QueryTimeout = "eventually" }, wantErr: true},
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
