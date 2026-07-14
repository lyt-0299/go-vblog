package audit

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestGormRepositoryUsesAuditTablesAndIdempotentEventID(t *testing.T) {
	db := openAuditTestDB(t)
	repo := NewGormRepository(db)
	ctx := context.Background()
	event := validEvent("event-1")

	if err := repo.InsertEvent(ctx, event); err != nil {
		t.Fatal(err)
	}
	if err := repo.InsertEvent(ctx, event); err != nil {
		t.Fatal(err)
	}
	var count int64
	if err := db.Model(&Event{}).Count(&count).Error; err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("event count=%d, want 1", count)
	}
	if !db.Migrator().HasTable("audit_events") || db.Migrator().HasTable("events") {
		t.Fatal("explicit audit_events table name was not used")
	}
	for _, name := range []string{
		"uk_audit_events_event_id", "idx_audit_events_actor_time",
		"idx_audit_events_resource_time", "idx_audit_events_request_id",
	} {
		if !db.Migrator().HasIndex(&Event{}, name) {
			t.Fatalf("missing named index %s", name)
		}
	}
}

func TestGormRepositoryOutboxRetryLifecycle(t *testing.T) {
	db := openAuditTestDB(t)
	repo := NewGormRepository(db)
	ctx := context.Background()
	event := validEvent("event-outbox")

	if err := repo.Enqueue(ctx, event); err != nil {
		t.Fatal(err)
	}
	items, err := repo.Pending(ctx, 10)
	if err != nil || len(items) != 1 {
		t.Fatalf("Pending() items=%d err=%v", len(items), err)
	}
	decoded, err := DecodeOutbox(items[0])
	if err != nil || decoded.EventID != event.EventID {
		t.Fatalf("DecodeOutbox() event=%#v err=%v", decoded, err)
	}

	next := time.Now().UTC().Add(time.Minute)
	if err := repo.MarkFailed(ctx, items[0].ID, fmt.Errorf("database unavailable"), next); err != nil {
		t.Fatal(err)
	}
	var failed Outbox
	if err := db.First(&failed, items[0].ID).Error; err != nil {
		t.Fatal(err)
	}
	if failed.Attempts != 1 || failed.LastError != "database unavailable" {
		t.Fatalf("failed outbox=%#v", failed)
	}
	if err := repo.MarkFailed(ctx, items[0].ID, fmt.Errorf("%s", strings.Repeat("中", 300)), next); err != nil {
		t.Fatal(err)
	}
	if err := db.First(&failed, items[0].ID).Error; err != nil {
		t.Fatal(err)
	}
	if len(failed.LastError) > 512 || !utf8.ValidString(failed.LastError) {
		t.Fatalf("last_error bytes=%d valid_utf8=%v", len(failed.LastError), utf8.ValidString(failed.LastError))
	}
	if err := repo.MarkPublished(ctx, items[0].ID); err != nil {
		t.Fatal(err)
	}
	var published Outbox
	if err := db.First(&published, items[0].ID).Error; err != nil {
		t.Fatal(err)
	}
	if published.PublishedAt == nil || published.LastError != "" {
		t.Fatalf("published outbox=%#v", published)
	}
}

func openAuditTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	dsn := fmt.Sprintf("file:audit-%s?mode=memory&cache=shared", t.Name())
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{TranslateError: true})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&Event{}, &Outbox{}); err != nil {
		t.Fatal(err)
	}
	return db
}

func validEvent(id string) Event {
	return Event{
		EventID: id, ActorType: "user", ActorID: 7, ActorName: "ops",
		ResourceType: "node", ResourceID: "42", Action: "node.create",
		Method: "POST", Path: "/api/v1/nodes", RequestID: "request-1",
		IP: "203.0.113.8", Success: true, StatusCode: 201,
		Payload: json.RawMessage(`{"node_id":42}`), OccurredAt: time.Now().UTC(),
	}
}
