package config

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	clientv3 "go.etcd.io/etcd/client/v3"
)

type EtcdClientConfig struct {
	Endpoints   []string
	DialTimeout time.Duration
	Username    string
	Password    string
	TLS         *tls.Config
}

type EtcdTLSFiles struct {
	CAFile     string
	CertFile   string
	KeyFile    string
	ServerName string
}

func BuildEtcdTLSConfig(files EtcdTLSFiles) (*tls.Config, error) {
	if strings.TrimSpace(files.CAFile) == "" && strings.TrimSpace(files.CertFile) == "" && strings.TrimSpace(files.KeyFile) == "" {
		return nil, nil
	}
	if strings.TrimSpace(files.CAFile) == "" || strings.TrimSpace(files.ServerName) == "" {
		return nil, errors.New("etcd CA file and ServerName are required when TLS is enabled")
	}
	caPEM, err := os.ReadFile(files.CAFile)
	if err != nil {
		return nil, fmt.Errorf("read etcd CA file: %w", err)
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(caPEM) {
		return nil, errors.New("etcd CA file contains no valid certificate")
	}
	config := &tls.Config{MinVersion: tls.VersionTLS12, RootCAs: roots, ServerName: files.ServerName}
	if (files.CertFile == "") != (files.KeyFile == "") {
		return nil, errors.New("etcd client certificate and key must be configured together")
	}
	if files.CertFile != "" {
		certificate, err := tls.LoadX509KeyPair(files.CertFile, files.KeyFile)
		if err != nil {
			return nil, fmt.Errorf("load etcd client certificate: %w", err)
		}
		config.Certificates = []tls.Certificate{certificate}
	}
	return config, nil
}

// OpenEtcdClient creates one process-wide client. The App owns Close; request
// handlers and watchers reuse the client's internal connection pool.
func OpenEtcdClient(config EtcdClientConfig) (*clientv3.Client, error) {
	endpoints := make([]string, 0, len(config.Endpoints))
	seen := make(map[string]struct{}, len(config.Endpoints))
	for _, endpoint := range config.Endpoints {
		endpoint = strings.TrimSpace(endpoint)
		if endpoint == "" {
			continue
		}
		if _, exists := seen[endpoint]; exists {
			continue
		}
		seen[endpoint] = struct{}{}
		endpoints = append(endpoints, endpoint)
	}
	if len(endpoints) == 0 {
		return nil, errors.New("at least one etcd endpoint is required")
	}
	if config.DialTimeout <= 0 {
		return nil, errors.New("positive etcd dial timeout is required")
	}
	if (strings.TrimSpace(config.Username) == "") != (config.Password == "") {
		return nil, errors.New("etcd username and password must be configured together")
	}
	return clientv3.New(clientv3.Config{
		Endpoints: endpoints, DialTimeout: config.DialTimeout,
		Username: config.Username, Password: config.Password, TLS: config.TLS,
	})
}

type ConfigWatchEvent struct {
	Value       []byte
	Revision    int64
	CompactedAt int64
	Err         error
}

type ConfigSource interface {
	Snapshot(context.Context, string) ([]byte, int64, error)
	Watch(context.Context, string, int64) <-chan ConfigWatchEvent
}

type EtcdConfigSource struct{ client *clientv3.Client }

func NewEtcdConfigSource(client *clientv3.Client) (*EtcdConfigSource, error) {
	if client == nil {
		return nil, errors.New("etcd client is required")
	}
	return &EtcdConfigSource{client: client}, nil
}

func (s *EtcdConfigSource) Snapshot(ctx context.Context, key string) ([]byte, int64, error) {
	response, err := s.client.Get(ctx, key)
	if err != nil {
		return nil, 0, fmt.Errorf("get etcd config: %w", err)
	}
	if len(response.Kvs) == 0 {
		return nil, response.Header.Revision, fmt.Errorf("etcd config key %q not found", key)
	}
	return append([]byte(nil), response.Kvs[0].Value...), response.Header.Revision, nil
}

func (s *EtcdConfigSource) Watch(ctx context.Context, key string, revision int64) <-chan ConfigWatchEvent {
	output := make(chan ConfigWatchEvent, 1)
	input := s.client.Watch(ctx, key, clientv3.WithRev(revision))
	go func() {
		defer close(output)
		for response := range input {
			if response.CompactRevision > 0 {
				select {
				case output <- ConfigWatchEvent{CompactedAt: response.CompactRevision}:
				case <-ctx.Done():
				}
				return
			}
			if err := response.Err(); err != nil {
				select {
				case output <- ConfigWatchEvent{Err: err}:
				case <-ctx.Done():
				}
				return
			}
			for _, event := range response.Events {
				select {
				case output <- ConfigWatchEvent{Value: append([]byte(nil), event.Kv.Value...), Revision: event.Kv.ModRevision}:
				case <-ctx.Done():
					return
				}
			}
		}
	}()
	return output
}

type ConfigWatcher struct {
	source ConfigSource
	key    string
	apply  func([]byte, int64) error
	retry  time.Duration
}

func NewConfigWatcher(source ConfigSource, key string, apply func([]byte, int64) error) (*ConfigWatcher, error) {
	if source == nil || key == "" || apply == nil {
		return nil, errors.New("config source, key and apply function are required")
	}
	return &ConfigWatcher{source: source, key: key, apply: apply, retry: 200 * time.Millisecond}, nil
}

func (w *ConfigWatcher) Run(ctx context.Context) error {
	value, revision, err := w.source.Snapshot(ctx, w.key)
	if err != nil {
		return err
	}
	if err := w.apply(value, revision); err != nil {
		return fmt.Errorf("apply config revision %d: %w", revision, err)
	}

	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		compacted := false
		interrupted := false
		for event := range w.source.Watch(ctx, w.key, revision+1) {
			if event.CompactedAt > 0 {
				compacted = true
				break
			}
			if event.Err != nil {
				interrupted = true
				break
			}
			if err := w.apply(event.Value, event.Revision); err != nil {
				return fmt.Errorf("apply config revision %d: %w", event.Revision, err)
			}
			revision = event.Revision
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if compacted {
			// Compaction means incremental history is gone. Refresh the complete
			// value and revision before opening the next Watch.
			value, revision, err = w.source.Snapshot(ctx, w.key)
			if err != nil {
				return fmt.Errorf("resnapshot compacted etcd config: %w", err)
			}
			if err := w.apply(value, revision); err != nil {
				return fmt.Errorf("apply config revision %d: %w", revision, err)
			}
			continue
		}
		// A transport error or a closed channel keeps the last valid config and
		// resumes from revision+1. It does not reapply an older snapshot.
		if interrupted || !compacted {
			if err := waitEtcdRetry(ctx, w.retry); err != nil {
				return err
			}
		}
	}
}

func waitEtcdRetry(ctx context.Context, delay time.Duration) error {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
