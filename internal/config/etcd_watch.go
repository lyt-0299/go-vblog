package config

import (
	"context"
	"errors"
	"fmt"

	clientv3 "go.etcd.io/etcd/client/v3"
)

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
				output <- ConfigWatchEvent{CompactedAt: response.CompactRevision}
				return
			}
			if err := response.Err(); err != nil {
				output <- ConfigWatchEvent{Err: err}
				return
			}
			for _, event := range response.Events {
				output <- ConfigWatchEvent{Value: append([]byte(nil), event.Kv.Value...), Revision: event.Kv.ModRevision}
			}
		}
	}()
	return output
}

type ConfigWatcher struct {
	source ConfigSource
	key    string
	apply  func([]byte, int64) error
}

func NewConfigWatcher(source ConfigSource, key string, apply func([]byte, int64) error) (*ConfigWatcher, error) {
	if source == nil || key == "" || apply == nil {
		return nil, errors.New("config source, key and apply function are required")
	}
	return &ConfigWatcher{source: source, key: key, apply: apply}, nil
}

func (w *ConfigWatcher) Run(ctx context.Context) error {
	for {
		value, revision, err := w.source.Snapshot(ctx, w.key)
		if err != nil {
			return err
		}
		if err := w.apply(value, revision); err != nil {
			return fmt.Errorf("apply config revision %d: %w", revision, err)
		}

		compacted := false
		for event := range w.source.Watch(ctx, w.key, revision+1) {
			if event.CompactedAt > 0 {
				compacted = true
				break
			}
			if event.Err != nil {
				return fmt.Errorf("watch etcd config: %w", event.Err)
			}
			if err := w.apply(event.Value, event.Revision); err != nil {
				return fmt.Errorf("apply config revision %d: %w", event.Revision, err)
			}
			revision = event.Revision
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if !compacted {
			return errors.New("etcd config watch closed")
		}
		// Compaction means incremental history is gone. Loop back to a fresh snapshot instead of guessing missed changes.
	}
}
