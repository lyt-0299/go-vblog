package migrate

import (
	"context"
	"io"
	"log/slog"
	"testing"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"

	"vblog-stage1-book-api/internal/audit"
	"vblog-stage1-book-api/internal/cmdb"
	"vblog-stage1-book-api/internal/rbac"
)

func TestRunDBIsIdempotentAndKeepsStageTableNames(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:vblog-stage18-migrate?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	if err := Verify(context.Background(), db); err == nil {
		t.Fatal("expected verification to fail before migration")
	}
	for range 2 {
		if err := RunDB(context.Background(), db, log); err != nil {
			t.Fatal(err)
		}
	}
	if err := Verify(context.Background(), db); err != nil {
		t.Fatal(err)
	}
	for _, model := range []any{&cmdb.Host{}, &audit.Event{}, &audit.Outbox{}, &rbac.Permission{}} {
		if !db.Migrator().HasTable(model) {
			t.Fatalf("expected table for %T", model)
		}
	}
	var permissionCount int64
	if err := db.Model(&rbac.Permission{}).Count(&permissionCount).Error; err != nil || permissionCount == 0 {
		t.Fatalf("seed permissions count=%d error=%v", permissionCount, err)
	}
}

func TestRunDBHonorsCanceledContext(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := RunDB(ctx, db, slog.Default()); err == nil {
		t.Fatal("expected canceled migration")
	}
}
