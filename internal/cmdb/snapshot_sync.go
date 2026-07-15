package cmdb

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
)

type SnapshotCheckpoint struct {
	Source  string
	RunID   string
	LastKey string
}

type SnapshotCheckpointStore interface {
	Load(context.Context, string) (SnapshotCheckpoint, error)
	Save(context.Context, SnapshotCheckpoint) error
	Clear(context.Context, string, string) error
}

type SnapshotStagingStore interface {
	// Stage is idempotent on runID+source+assetKey and must not update official assets.
	Stage(context.Context, string, AssetSnapshot) error
	// Reconcile promotes the complete run, deletes missing official assets according
	// to policy, and records the source watermark in one database transaction.
	Reconcile(context.Context, string, string, time.Time) error
}

// SnapshotSynchronizer keeps incomplete Mongo reads in staging. A cursor failure
// leaves the checkpoint for retry and never calls Reconcile.
type SnapshotSynchronizer struct {
	snapshots   *MongoSnapshotStore
	checkpoints SnapshotCheckpointStore
	staging     SnapshotStagingStore
	now         func() time.Time
}

func NewSnapshotSynchronizer(snapshots *MongoSnapshotStore, checkpoints SnapshotCheckpointStore, staging SnapshotStagingStore) (*SnapshotSynchronizer, error) {
	if snapshots == nil || checkpoints == nil || staging == nil {
		return nil, errors.New("snapshot store, checkpoint store and staging store are required")
	}
	return &SnapshotSynchronizer{snapshots: snapshots, checkpoints: checkpoints, staging: staging, now: time.Now}, nil
}

func (s *SnapshotSynchronizer) Run(ctx context.Context, source, runID string) error {
	source, runID = strings.TrimSpace(source), strings.TrimSpace(runID)
	if source == "" || runID == "" {
		return errors.New("snapshot source and run id are required")
	}
	checkpoint, err := s.checkpoints.Load(ctx, source)
	if err != nil {
		return fmt.Errorf("load snapshot checkpoint: %w", err)
	}
	if checkpoint.RunID != "" && checkpoint.RunID != runID {
		return fmt.Errorf("source %s has unfinished run %s", source, checkpoint.RunID)
	}
	checkpoint.Source, checkpoint.RunID = source, runID

	filter := bson.D{{Key: "source", Value: source}}
	if checkpoint.LastKey != "" {
		filter = append(filter, bson.E{Key: "asset_key", Value: bson.D{{Key: "$gt", Value: checkpoint.LastKey}}})
	}
	err = s.snapshots.Scan(ctx, filter, func(snapshot AssetSnapshot) error {
		if snapshot.Source != source {
			return fmt.Errorf("snapshot source %q does not match run source %q", snapshot.Source, source)
		}
		if checkpoint.LastKey != "" && snapshot.AssetKey <= checkpoint.LastKey {
			return fmt.Errorf("snapshot key %q is not after checkpoint %q", snapshot.AssetKey, checkpoint.LastKey)
		}
		if err := s.staging.Stage(ctx, runID, snapshot); err != nil {
			return fmt.Errorf("stage snapshot %s: %w", snapshot.AssetKey, err)
		}
		checkpoint.LastKey = snapshot.AssetKey
		if err := s.checkpoints.Save(ctx, checkpoint); err != nil {
			return fmt.Errorf("save checkpoint %s: %w", snapshot.AssetKey, err)
		}
		return nil
	})
	if err != nil {
		return err
	}
	if err := s.staging.Reconcile(ctx, source, runID, s.now().UTC()); err != nil {
		return fmt.Errorf("reconcile snapshot run: %w", err)
	}
	if err := s.checkpoints.Clear(ctx, source, runID); err != nil {
		return fmt.Errorf("clear completed checkpoint: %w", err)
	}
	return nil
}
