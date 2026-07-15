package cmdb

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

var ErrSnapshotRunIncomplete = errors.New("snapshot run is incomplete")

type SnapshotRunStatus struct {
	RunID    string
	Complete bool
	Failed   bool
	Page     int
	LastID   string
}

type SnapshotRunReader interface {
	Status(context.Context, string) (SnapshotRunStatus, error)
}

type SnapshotPromoter interface {
	ReplaceFormalAssets(context.Context, string) error
}

// PromoteCompletedSnapshot is the only gate from staging to formal CMDB data.
// A page failure leaves the previous formal dataset untouched.
func PromoteCompletedSnapshot(ctx context.Context, runID string, runs SnapshotRunReader, promoter SnapshotPromoter) error {
	runID = strings.TrimSpace(runID)
	if runID == "" || runs == nil || promoter == nil {
		return errors.New("run id, snapshot run reader and promoter are required")
	}
	status, err := runs.Status(ctx, runID)
	if err != nil {
		return fmt.Errorf("read snapshot run %s: %w", runID, err)
	}
	if status.RunID != runID || !status.Complete || status.Failed {
		return fmt.Errorf("%w: run_id=%s page=%d last_id=%s", ErrSnapshotRunIncomplete, runID, status.Page, status.LastID)
	}
	if err := promoter.ReplaceFormalAssets(ctx, runID); err != nil {
		return fmt.Errorf("promote snapshot run %s: %w", runID, err)
	}
	return nil
}
