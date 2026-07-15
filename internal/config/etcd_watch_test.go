package config

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"
)

type fakeConfigSource struct {
	snapshots []struct {
		value    string
		revision int64
	}
	watches [][]ConfigWatchEvent
}

func (f *fakeConfigSource) Snapshot(context.Context, string) ([]byte, int64, error) {
	item := f.snapshots[0]
	f.snapshots = f.snapshots[1:]
	return []byte(item.value), item.revision, nil
}

func (f *fakeConfigSource) Watch(context.Context, string, int64) <-chan ConfigWatchEvent {
	events := f.watches[0]
	f.watches = f.watches[1:]
	output := make(chan ConfigWatchEvent, len(events))
	for _, event := range events {
		output <- event
	}
	close(output)
	return output
}

func TestConfigWatcherResnapshotsAfterCompaction(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	source := &fakeConfigSource{
		snapshots: []struct {
			value    string
			revision int64
		}{{"v1", 10}, {"v3", 30}},
		watches: [][]ConfigWatchEvent{{{Value: []byte("v2"), Revision: 11}, {CompactedAt: 20}}},
	}
	var applied []string
	watcher, _ := NewConfigWatcher(source, "/vblog/config", func(value []byte, _ int64) error {
		applied = append(applied, string(value))
		if string(value) == "v3" {
			cancel()
		}
		return nil
	})
	err := watcher.Run(ctx)
	if err == nil || !reflect.DeepEqual(applied, []string{"v1", "v2", "v3"}) {
		t.Fatalf("applied=%v err=%v", applied, err)
	}
}

func TestConfigWatcherResumesFromLastRevisionAfterChannelClose(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	source := &fakeConfigSource{
		snapshots: []struct {
			value    string
			revision int64
		}{{"v1", 10}},
		watches: [][]ConfigWatchEvent{{{Value: []byte("v2"), Revision: 11}}, {{Value: []byte("v3"), Revision: 12}}},
	}
	var applied []string
	watcher, _ := NewConfigWatcher(source, "/vblog/config", func(value []byte, _ int64) error {
		applied = append(applied, string(value))
		if string(value) == "v3" {
			cancel()
		}
		return nil
	})
	watcher.retry = time.Millisecond
	err := watcher.Run(ctx)
	if !errors.Is(err, context.Canceled) || !reflect.DeepEqual(applied, []string{"v1", "v2", "v3"}) {
		t.Fatalf("applied=%v err=%v", applied, err)
	}
}
