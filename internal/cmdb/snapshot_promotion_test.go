package cmdb

import (
	"context"
	"errors"
	"testing"
)

type fakeSnapshotRunReader struct{ status SnapshotRunStatus }

func (f fakeSnapshotRunReader) Status(context.Context, string) (SnapshotRunStatus, error) {
	return f.status, nil
}

type fakeSnapshotPromoter struct{ calls int }

func (f *fakeSnapshotPromoter) ReplaceFormalAssets(context.Context, string) error {
	f.calls++
	return nil
}

func TestIncompleteStagingSnapshotNeverChangesFormalAssets(t *testing.T) {
	promoter := &fakeSnapshotPromoter{}
	err := PromoteCompletedSnapshot(context.Background(), "run-7", fakeSnapshotRunReader{status: SnapshotRunStatus{
		RunID: "run-7", Complete: false, Failed: true, Page: 3, LastID: "host:200",
	}}, promoter)
	if !errors.Is(err, ErrSnapshotRunIncomplete) || promoter.calls != 0 {
		t.Fatalf("formal assets changed for incomplete staging run: calls=%d err=%v", promoter.calls, err)
	}
}

func TestCompletedStagingSnapshotPromotesExactlyOnce(t *testing.T) {
	promoter := &fakeSnapshotPromoter{}
	err := PromoteCompletedSnapshot(context.Background(), "run-8", fakeSnapshotRunReader{status: SnapshotRunStatus{
		RunID: "run-8", Complete: true, Page: 4, LastID: "host:300",
	}}, promoter)
	if err != nil || promoter.calls != 1 {
		t.Fatalf("calls=%d err=%v", promoter.calls, err)
	}
}
