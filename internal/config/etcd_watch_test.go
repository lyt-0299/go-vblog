package config

import (
	"context"
	"reflect"
	"testing"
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
	source := &fakeConfigSource{
		snapshots: []struct {
			value    string
			revision int64
		}{{"v1", 10}, {"v3", 30}},
		watches: [][]ConfigWatchEvent{
			{{Value: []byte("v2"), Revision: 11}, {CompactedAt: 20}},
			{{Err: context.Canceled}},
		},
	}
	var applied []string
	watcher, _ := NewConfigWatcher(source, "/vblog/config", func(value []byte, _ int64) error {
		applied = append(applied, string(value))
		return nil
	})
	err := watcher.Run(context.Background())
	if err == nil || !reflect.DeepEqual(applied, []string{"v1", "v2", "v3"}) {
		t.Fatalf("applied=%v err=%v", applied, err)
	}
}
