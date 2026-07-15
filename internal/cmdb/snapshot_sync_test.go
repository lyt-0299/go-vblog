package cmdb

import (
	"context"
	"errors"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

type memoryCheckpointStore struct {
	checkpoint SnapshotCheckpoint
	saves      []string
	cleared    bool
}

func (m *memoryCheckpointStore) Load(context.Context, string) (SnapshotCheckpoint, error) {
	return m.checkpoint, nil
}
func (m *memoryCheckpointStore) Save(_ context.Context, checkpoint SnapshotCheckpoint) error {
	m.checkpoint = checkpoint
	m.saves = append(m.saves, checkpoint.LastKey)
	return nil
}
func (m *memoryCheckpointStore) Clear(context.Context, string, string) error {
	m.cleared = true
	m.checkpoint = SnapshotCheckpoint{}
	return nil
}

type memoryStagingStore struct {
	keys       []string
	reconciled bool
}

func (m *memoryStagingStore) Stage(_ context.Context, _ string, snapshot AssetSnapshot) error {
	m.keys = append(m.keys, snapshot.AssetKey)
	return nil
}
func (m *memoryStagingStore) Reconcile(context.Context, string, string, time.Time) error {
	m.reconciled = true
	return nil
}

type sequenceFinder struct{ cursors []mongoSnapshotCursor }

func (f *sequenceFinder) Find(context.Context, any, ...options.Lister[options.FindOptions]) (mongoSnapshotCursor, error) {
	cursor := f.cursors[0]
	f.cursors = f.cursors[1:]
	return cursor, nil
}

func TestSnapshotSynchronizerResumesAndReconcilesOnlyCompleteRun(t *testing.T) {
	middle := errors.New("cursor interrupted")
	finder := &sequenceFinder{cursors: []mongoSnapshotCursor{
		&fakeMongoCursor{items: []AssetSnapshot{{AssetKey: "asset-1", Source: "gitlab"}}, iterateErr: middle},
		&fakeMongoCursor{items: []AssetSnapshot{{AssetKey: "asset-2", Source: "gitlab"}}},
	}}
	store := newMongoSnapshotStore(&fakeMongoCollection{}, finder)
	checkpoints := &memoryCheckpointStore{}
	staging := &memoryStagingStore{}
	syncer, err := NewSnapshotSynchronizer(store, checkpoints, staging)
	if err != nil {
		t.Fatal(err)
	}
	if err := syncer.Run(context.Background(), "gitlab", "run-7"); !errors.Is(err, middle) {
		t.Fatalf("first run err=%v", err)
	}
	if staging.reconciled || checkpoints.checkpoint.LastKey != "asset-1" {
		t.Fatalf("reconciled=%v checkpoint=%+v", staging.reconciled, checkpoints.checkpoint)
	}
	if err := syncer.Run(context.Background(), "gitlab", "run-7"); err != nil {
		t.Fatal(err)
	}
	if !staging.reconciled || !checkpoints.cleared || len(staging.keys) != 2 {
		t.Fatalf("staging=%+v checkpoint=%+v", staging, checkpoints)
	}
}

func TestSnapshotSynchronizerRejectsDifferentRunWhileCheckpointExists(t *testing.T) {
	store := newMongoSnapshotStore(&fakeMongoCollection{}, &sequenceFinder{})
	checkpoints := &memoryCheckpointStore{checkpoint: SnapshotCheckpoint{Source: "gitlab", RunID: "run-old", LastKey: "asset-9"}}
	syncer, _ := NewSnapshotSynchronizer(store, checkpoints, &memoryStagingStore{})
	err := syncer.Run(context.Background(), "gitlab", "run-new")
	if err == nil {
		t.Fatal("expected unfinished run conflict")
	}
}
