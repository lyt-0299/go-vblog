package release

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func openReleaseTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	dsn := fmt.Sprintf("file:release_%s?mode=memory&cache=shared", strings.ReplaceAll(t.Name(), "/", "_"))
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{TranslateError: true})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatalf("get sql db: %v", err)
	}
	sqlDB.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = sqlDB.Close() })
	if err := db.AutoMigrate(&Release{}, &Approval{}); err != nil {
		t.Fatalf("migrate release models: %v", err)
	}
	return db
}

func TestGormRepositoryDecisionAndRunBindingUseCAS(t *testing.T) {
	db := openReleaseTestDB(t)
	repo := NewGormRepository(db)
	item := testRelease(1, "prod")
	if err := repo.Create(context.Background(), &item); err != nil {
		t.Fatal(err)
	}
	approval := Approval{ReleaseID: item.ID, ApproverID: 2, Decision: "approve"}
	if err := repo.Decide(context.Background(), item, approval, StatusApproved); err != nil {
		t.Fatal(err)
	}
	if err := repo.Decide(context.Background(), item, approval, StatusApproved); !errors.Is(err, ErrConflict) {
		t.Fatalf("replayed stale decision error = %v, want conflict", err)
	}
	if err := repo.BindRun(context.Background(), item.ID, 42); err != nil {
		t.Fatal(err)
	}
	stored, err := repo.Get(context.Background(), item.ID)
	if err != nil {
		t.Fatal(err)
	}
	if stored.Status != StatusSubmitted || stored.PipelineRunID == nil || *stored.PipelineRunID != 42 {
		t.Fatalf("stored release = %#v", stored)
	}
	storedApproval, err := repo.GetApproval(context.Background(), item.ID)
	if err != nil || storedApproval == nil || storedApproval.ApproverID != 2 {
		t.Fatalf("stored approval = %#v, error = %v", storedApproval, err)
	}
	if err := repo.BindRun(context.Background(), item.ID, 43); !errors.Is(err, ErrConflict) {
		t.Fatalf("second bind error = %v, want conflict", err)
	}
	second := testRelease(3, "prod")
	if err := repo.Create(context.Background(), &second); err != nil {
		t.Fatal(err)
	}
	if err := repo.Decide(context.Background(), second, Approval{
		ReleaseID: second.ID, ApproverID: 2, Decision: "approve",
	}, StatusApproved); err != nil {
		t.Fatal(err)
	}
	if err := repo.BindRun(context.Background(), second.ID, 42); !errors.Is(err, ErrConflict) {
		t.Fatalf("duplicate run binding error = %v, want conflict", err)
	}
	var approvalCount int64
	if err := db.Model(&Approval{}).Count(&approvalCount).Error; err != nil || approvalCount != 2 {
		t.Fatalf("approval count = %d, error = %v", approvalCount, err)
	}
}

func TestGormRepositoryRollsBackApprovalWhenStateChanged(t *testing.T) {
	db := openReleaseTestDB(t)
	repo := NewGormRepository(db)
	item := testRelease(1, "prod")
	if err := repo.Create(context.Background(), &item); err != nil {
		t.Fatal(err)
	}
	if err := db.Model(&Release{}).Where("id = ?", item.ID).Update("status", StatusRejected).Error; err != nil {
		t.Fatal(err)
	}
	err := repo.Decide(context.Background(), item, Approval{
		ReleaseID: item.ID, ApproverID: 2, Decision: "approve",
	}, StatusApproved)
	if !errors.Is(err, ErrConflict) {
		t.Fatalf("Decide() error = %v, want conflict", err)
	}
	var approvalCount int64
	if err := db.Model(&Approval{}).Count(&approvalCount).Error; err != nil || approvalCount != 0 {
		t.Fatalf("failed decision left approval rows: count = %d, error = %v", approvalCount, err)
	}
}

func TestGormRepositoryListUsesAuthorizationScopeForCountAndRows(t *testing.T) {
	db := openReleaseTestDB(t)
	repo := NewGormRepository(db)
	for _, environment := range []string{"prod", "test", "dev"} {
		item := testRelease(1, environment)
		if err := repo.Create(context.Background(), &item); err != nil {
			t.Fatal(err)
		}
	}
	items, total, err := repo.List(context.Background(), Filter{
		Environments: []string{"prod", "test"}, Page: 1, Size: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	if total != 2 || len(items) != 1 || items[0].Environment == "dev" {
		t.Fatalf("total = %d, items = %#v", total, items)
	}
	all, allTotal, err := repo.List(context.Background(), Filter{
		Environments: []string{"*"}, Page: 1, Size: 10,
	})
	if err != nil || allTotal != 3 || len(all) != 3 {
		t.Fatalf("wildcard total = %d, items = %d, error = %v", allTotal, len(all), err)
	}
	empty, emptyTotal, err := repo.List(context.Background(), Filter{Page: 1, Size: 10})
	if err != nil || emptyTotal != 0 || len(empty) != 0 {
		t.Fatalf("empty scope total = %d, items = %d, error = %v", emptyTotal, len(empty), err)
	}
}

func testRelease(applicantID uint, environment string) Release {
	return Release{
		ApplicationID: 1, Environment: environment, Namespace: "vblog",
		Deployment: "api", Container: "app", GitCommit: "abcdef1",
		Image:       "registry.example.com/vblog@sha256:" + strings.Repeat("a", 64),
		ApplicantID: applicantID, Status: StatusPendingApproval,
	}
}
