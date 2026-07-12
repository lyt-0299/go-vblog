package redisclient

import (
	"context"
	"testing"
	"time"
)

func TestNewRejectsInvalidConfigBeforeDial(t *testing.T) {
	_, err := New(context.Background(), Config{})
	if err == nil {
		t.Fatal("expected invalid config error")
	}
}

func TestConfigValidate(t *testing.T) {
	cfg := Config{
		Address:      "127.0.0.1:6379",
		PoolSize:     5,
		DialTimeout:  time.Second,
		ReadTimeout:  time.Second,
		WriteTimeout: time.Second,
	}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("Validate() error = %v", err)
	}
}
