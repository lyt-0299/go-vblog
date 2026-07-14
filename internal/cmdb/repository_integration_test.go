package cmdb

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func openCMDBTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	dsn := fmt.Sprintf("file:cmdb_%s?mode=memory&cache=shared", strings.ReplaceAll(t.Name(), "/", "_"))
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
	if err := db.AutoMigrate(&Host{}, &AssetChange{}, &SyncRun{}, &Credential{}); err != nil {
		t.Fatalf("migrate cmdb models: %v", err)
	}
	return db
}

func TestCMDBModelsUseExplicitTableNames(t *testing.T) {
	db := openCMDBTestDB(t)
	for _, table := range []string{"cmdb_hosts", "cmdb_asset_changes", "cmdb_sync_runs", "cmdb_credentials"} {
		if !db.Migrator().HasTable(table) {
			t.Fatalf("expected table %s", table)
		}
	}
	for _, stale := range []string{"hosts", "asset_changes", "sync_runs", "credentials"} {
		if db.Migrator().HasTable(stale) {
			t.Fatalf("unexpected implicit table %s", stale)
		}
	}
}

func TestGormRepositoryListHostsUsesSameScopesForCountAndFind(t *testing.T) {
	db := openCMDBTestDB(t)
	repo := NewGormRepository(db)
	hosts := []Host{
		manualHost("api-prod-01", "prod", HostStatusActive),
		manualHost("worker-prod-01", "prod", HostStatusActive),
		manualHost("api-prod-old", "prod", HostStatusRetired),
		manualHost("api-test-01", "test", HostStatusActive),
		manualHost("api-dev-01", "dev", HostStatusActive),
	}
	if err := repo.CreateHosts(context.Background(), hosts); err != nil {
		t.Fatalf("seed hosts: %v", err)
	}

	filter := HostFilter{
		Keyword: " API ", Status: HostStatusActive,
		Environments: []string{"prod", "test"}, Page: 1, PageSize: 1,
	}
	firstPage, total, err := repo.ListHosts(context.Background(), filter)
	if err != nil {
		t.Fatal(err)
	}
	if total != 2 || len(firstPage) != 1 {
		t.Fatalf("total=%d items=%+v", total, firstPage)
	}
	if firstPage[0].Status != HostStatusActive || !strings.Contains(firstPage[0].Hostname, "api") || firstPage[0].Environment == "dev" {
		t.Fatalf("item escaped filter scopes: %+v", firstPage[0])
	}

	filter.Page = 2
	secondPage, secondTotal, err := repo.ListHosts(context.Background(), filter)
	if err != nil {
		t.Fatal(err)
	}
	if secondTotal != total || len(secondPage) != 1 || secondPage[0].ID == firstPage[0].ID {
		t.Fatalf("page2 total=%d items=%+v", secondTotal, secondPage)
	}

	filter.Environments = nil
	empty, emptyTotal, err := repo.ListHosts(context.Background(), filter)
	if err != nil {
		t.Fatal(err)
	}
	if emptyTotal != 0 || len(empty) != 0 {
		t.Fatalf("empty authorization scope leaked hosts: total=%d items=%+v", emptyTotal, empty)
	}

	filter = HostFilter{Environments: []string{"*"}, Page: 1, PageSize: 100}
	all, allTotal, err := repo.ListHosts(context.Background(), filter)
	if err != nil {
		t.Fatal(err)
	}
	if allTotal != int64(len(hosts)) || len(all) != len(hosts) {
		t.Fatalf("wildcard scope total=%d items=%d", allTotal, len(all))
	}
}

func TestGormRepositoryUpdateIsOptimisticAtomicAndDoesNotMutateFields(t *testing.T) {
	db := openCMDBTestDB(t)
	repo := NewGormRepository(db)
	host := manualHost("api-prod-01", "prod", HostStatusActive)
	if err := repo.CreateHost(context.Background(), &host); err != nil {
		t.Fatal(err)
	}
	fields := map[string]any{"status": HostStatusRetiring}
	changes := []AssetChange{NewChange(host.ID, 7, "request-1", "status", HostStatusActive, HostStatusRetiring)}
	updated, err := repo.UpdateHost(context.Background(), host, host.Version, fields, changes)
	if err != nil {
		t.Fatal(err)
	}
	if _, mutated := fields["version"]; mutated || len(fields) != 1 || fields["status"] != HostStatusRetiring {
		t.Fatalf("repository modified caller fields: %#v", fields)
	}
	if updated.Status != HostStatusRetiring || updated.Version != host.Version+1 {
		t.Fatalf("updated=%+v", updated)
	}
	var auditCount int64
	if err := db.Model(&AssetChange{}).Count(&auditCount).Error; err != nil || auditCount != 1 {
		t.Fatalf("audit count=%d err=%v", auditCount, err)
	}

	_, err = repo.UpdateHost(context.Background(), host, host.Version, map[string]any{"status": HostStatusRetired}, changes)
	if !errors.Is(err, ErrHostConflict) {
		t.Fatalf("stale update err=%v", err)
	}
	if err := db.Model(&AssetChange{}).Count(&auditCount).Error; err != nil || auditCount != 1 {
		t.Fatalf("stale update wrote audit rows: count=%d err=%v", auditCount, err)
	}
}

func TestGormRepositoryMapsDuplicateCreateAndUpdate(t *testing.T) {
	db := openCMDBTestDB(t)
	repo := NewGormRepository(db)
	first := manualHost("api-prod-01", "prod", HostStatusActive)
	second := manualHost("api-prod-02", "prod", HostStatusActive)
	if err := repo.CreateHost(context.Background(), &first); err != nil {
		t.Fatal(err)
	}
	if err := repo.CreateHost(context.Background(), &second); err != nil {
		t.Fatal(err)
	}
	duplicate := manualHost(first.Hostname, "test", HostStatusActive)
	if err := repo.CreateHost(context.Background(), &duplicate); !errors.Is(err, ErrHostAlreadyExists) {
		t.Fatalf("duplicate create err=%v", err)
	}

	_, err := repo.UpdateHost(context.Background(), second, second.Version, map[string]any{
		"hostname": first.Hostname, "external_id": first.ExternalID,
	}, []AssetChange{NewChange(second.ID, 7, "request-2", "hostname", second.Hostname, first.Hostname)})
	if !errors.Is(err, ErrHostAlreadyExists) {
		t.Fatalf("duplicate update err=%v", err)
	}
	stored, err := repo.GetHost(context.Background(), second.ID)
	if err != nil {
		t.Fatal(err)
	}
	if stored.Hostname != second.Hostname || stored.Version != second.Version {
		t.Fatalf("failed transaction was not rolled back: %+v", stored)
	}
	var auditCount int64
	if err := db.Model(&AssetChange{}).Count(&auditCount).Error; err != nil || auditCount != 0 {
		t.Fatalf("duplicate update wrote audit rows: count=%d err=%v", auditCount, err)
	}
}

func manualHost(hostname, environment, status string) Host {
	return Host{
		Provider: "manual", ExternalID: hostname, Hostname: hostname,
		Environment: environment, Status: status, Version: 1,
	}
}
