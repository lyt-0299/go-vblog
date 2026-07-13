package cmdb

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"reflect"
	"testing"

	"vblog-stage1-book-api/internal/pkg/apperror"
)

type scopeRepository struct {
	filter  HostFilter
	created *Host
	batch   []Host
	host    Host
}

func (r *scopeRepository) CreateHost(_ context.Context, item *Host) error {
	copyOfItem := *item
	r.created = &copyOfItem
	return nil
}

func (r *scopeRepository) CreateHosts(_ context.Context, items []Host) error {
	r.batch = append(r.batch, items...)
	return nil
}
func (r *scopeRepository) GetHost(context.Context, uint) (Host, error) { return r.host, nil }
func (r *scopeRepository) ListHosts(_ context.Context, filter HostFilter) ([]Host, int64, error) {
	r.filter = filter
	return []Host{}, 0, nil
}
func (*scopeRepository) UpdateHost(context.Context, Host, uint, map[string]any, []AssetChange) (Host, error) {
	return Host{}, nil
}
func (*scopeRepository) UpsertDiscoveredHost(context.Context, DiscoveredHost) (bool, error) {
	return false, nil
}
func (*scopeRepository) CreateSyncRun(context.Context, *SyncRun) error { return nil }
func (*scopeRepository) FinishSyncRun(context.Context, *SyncRun) error { return nil }

func TestListHostsPassesEnvironmentScopeToRepository(t *testing.T) {
	repo := &scopeRepository{}
	service := NewService(repo, slog.New(slog.NewTextHandler(io.Discard, nil)))
	_, err := service.ListHosts(context.Background(), "api", "active", 1, 20, []string{"test"})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(repo.filter.Environments, []string{"test"}) {
		t.Fatalf("filter=%#v", repo.filter)
	}
}

func TestCreateHostRejectsEnvironmentOutsideScope(t *testing.T) {
	repo := &scopeRepository{}
	service := NewService(repo, slog.New(slog.NewTextHandler(io.Discard, nil)))
	_, err := service.CreateHost(context.Background(), CreateHostRequest{
		Hostname: "prod-api-01", Environment: "prod",
	}, []string{"test"})
	appErr, ok := apperror.From(err)
	if !ok || appErr.HTTPStatus != http.StatusForbidden || repo.created != nil {
		t.Fatalf("error=%v created=%#v", err, repo.created)
	}
}

func TestUpdateOutsideScopeLooksNotFound(t *testing.T) {
	repo := &scopeRepository{host: Host{ID: 9, Hostname: "prod-api-01", Environment: "prod", Version: 1}}
	service := NewService(repo, slog.New(slog.NewTextHandler(io.Discard, nil)))
	name := "changed"
	_, err := service.UpdateHost(context.Background(), 9, 2, "request-1", UpdateHostRequest{
		Hostname: &name, Version: 1,
	}, []string{"test"})
	appErr, ok := apperror.From(err)
	if !ok || appErr.HTTPStatus != http.StatusNotFound {
		t.Fatalf("error=%v", err)
	}
}
