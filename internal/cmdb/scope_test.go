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
	filter         HostFilter
	created        *Host
	createErr      error
	createBatchErr error
	batch          []Host
	host           Host
	getCalls       int
	updateFields   map[string]any
	updateVersion  uint
	updateErr      error
}

func (r *scopeRepository) CreateHost(_ context.Context, item *Host) error {
	copyOfItem := *item
	r.created = &copyOfItem
	return r.createErr
}

func (r *scopeRepository) CreateHosts(_ context.Context, items []Host) error {
	r.batch = append(r.batch, items...)
	return r.createBatchErr
}
func (r *scopeRepository) GetHost(context.Context, uint) (Host, error) {
	r.getCalls++
	return r.host, nil
}
func (r *scopeRepository) ListHosts(_ context.Context, filter HostFilter) ([]Host, int64, error) {
	r.filter = filter
	return []Host{}, 0, nil
}
func (r *scopeRepository) UpdateHost(_ context.Context, old Host, version uint, fields map[string]any, _ []AssetChange) (Host, error) {
	r.updateFields = make(map[string]any, len(fields))
	for name, value := range fields {
		r.updateFields[name] = value
	}
	r.updateVersion = version
	if r.updateErr != nil {
		return Host{}, r.updateErr
	}
	if value, ok := fields["hostname"].(string); ok {
		old.Hostname = value
	}
	if value, ok := fields["external_id"].(string); ok {
		old.ExternalID = value
	}
	if value, ok := fields["private_ip"].(string); ok {
		old.PrivateIP = value
	}
	if value, ok := fields["public_ip"].(string); ok {
		old.PublicIP = value
	}
	if value, ok := fields["status"].(string); ok {
		old.Status = value
	}
	old.Version++
	return old, nil
}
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

func TestCreateHostNormalizesSingleRequestAndReturnsDTO(t *testing.T) {
	repo := &scopeRepository{}
	service := NewService(repo, slog.New(slog.NewTextHandler(io.Discard, nil)))
	item, err := service.CreateHost(context.Background(), CreateHostRequest{
		Hostname: " API-PROD-01 ", PrivateIP: " 2001:0db8:0:0::1 ",
		PublicIP: " 192.0.2.10 ", OS: " Rocky Linux ", Environment: " PROD ",
	}, []string{"prod"})
	if err != nil {
		t.Fatal(err)
	}
	if item.Hostname != "api-prod-01" || item.PrivateIP != "2001:db8::1" || item.PublicIP != "192.0.2.10" || item.Version != 1 {
		t.Fatalf("response=%+v", item)
	}
	if repo.created == nil || repo.created.ExternalID != "api-prod-01" || repo.created.Environment != "prod" {
		t.Fatalf("created=%+v", repo.created)
	}
}

func TestCreateHostMapsDatabaseDuplicateToConflict(t *testing.T) {
	repo := &scopeRepository{createErr: ErrHostAlreadyExists}
	service := NewService(repo, slog.New(slog.NewTextHandler(io.Discard, nil)))
	_, err := service.CreateHost(context.Background(), CreateHostRequest{
		Hostname: "api-prod-01", Environment: "prod",
	}, []string{"prod"})
	appErr, ok := apperror.From(err)
	if !ok || appErr.HTTPStatus != http.StatusConflict {
		t.Fatalf("error=%v", err)
	}
}

func TestCreateHostRejectsInvalidHostnameAndIP(t *testing.T) {
	tests := []CreateHostRequest{
		{Hostname: "bad_name", Environment: "prod"},
		{Hostname: "api-prod-01", PrivateIP: "999.1.1.1", Environment: "prod"},
	}
	for _, req := range tests {
		repo := &scopeRepository{}
		service := NewService(repo, slog.New(slog.NewTextHandler(io.Discard, nil)))
		_, err := service.CreateHost(context.Background(), req, []string{"prod"})
		appErr, ok := apperror.From(err)
		if !ok || appErr.HTTPStatus != http.StatusBadRequest || repo.created != nil {
			t.Fatalf("req=%+v error=%v created=%+v", req, err, repo.created)
		}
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

func TestUpdateHostValidatesVersionBeforeLoading(t *testing.T) {
	repo := &scopeRepository{}
	service := NewService(repo, slog.New(slog.NewTextHandler(io.Discard, nil)))
	_, err := service.UpdateHost(context.Background(), 9, 2, "request-1", UpdateHostRequest{}, []string{"prod"})
	appErr, ok := apperror.From(err)
	if !ok || appErr.HTTPStatus != http.StatusBadRequest || repo.getCalls != 0 {
		t.Fatalf("error=%v get_calls=%d", err, repo.getCalls)
	}
}

func TestUpdateHostNormalizesFieldsAndManualIdentity(t *testing.T) {
	repo := &scopeRepository{host: Host{
		ID: 9, Provider: "manual", ExternalID: "api-prod-01", Hostname: "api-prod-01",
		PrivateIP: "10.0.0.1", Environment: "prod", Status: HostStatusActive, Version: 2,
	}}
	service := NewService(repo, slog.New(slog.NewTextHandler(io.Discard, nil)))
	hostname := " API-PROD-02 "
	privateIP := "2001:0db8::2"
	status := " RETIRING "
	item, err := service.UpdateHost(context.Background(), 9, 2, "request-1", UpdateHostRequest{
		Hostname: &hostname, PrivateIP: &privateIP, Status: &status, Version: 2,
	}, []string{"prod"})
	if err != nil {
		t.Fatal(err)
	}
	if item.Hostname != "api-prod-02" || item.PrivateIP != "2001:db8::2" || item.Status != HostStatusRetiring || item.Version != 3 {
		t.Fatalf("response=%+v", item)
	}
	if repo.updateFields["external_id"] != "api-prod-02" || repo.updateVersion != 2 {
		t.Fatalf("fields=%#v version=%d", repo.updateFields, repo.updateVersion)
	}
}

func TestUpdateHostRejectsStaleVersionAndInvalidStatus(t *testing.T) {
	host := Host{ID: 9, Environment: "prod", Status: HostStatusActive, Version: 2}
	for _, tt := range []struct {
		name    string
		request UpdateHostRequest
		status  int
	}{
		{name: "stale version", request: UpdateHostRequest{Version: 1}, status: http.StatusConflict},
		{name: "invalid status", request: UpdateHostRequest{Version: 2, Status: stringPointer("broken")}, status: http.StatusBadRequest},
	} {
		t.Run(tt.name, func(t *testing.T) {
			repo := &scopeRepository{host: host}
			service := NewService(repo, slog.New(slog.NewTextHandler(io.Discard, nil)))
			_, err := service.UpdateHost(context.Background(), 9, 2, "request-1", tt.request, []string{"prod"})
			appErr, ok := apperror.From(err)
			if !ok || appErr.HTTPStatus != tt.status || repo.updateFields != nil {
				t.Fatalf("error=%v fields=%#v", err, repo.updateFields)
			}
		})
	}
}

func TestUpdateHostMapsDatabaseDuplicateToConflict(t *testing.T) {
	repo := &scopeRepository{
		host:      Host{ID: 9, Provider: "manual", ExternalID: "old", Hostname: "old", Environment: "prod", Version: 1},
		updateErr: ErrHostAlreadyExists,
	}
	service := NewService(repo, slog.New(slog.NewTextHandler(io.Discard, nil)))
	hostname := "existing"
	_, err := service.UpdateHost(context.Background(), 9, 2, "request-1", UpdateHostRequest{Hostname: &hostname, Version: 1}, []string{"prod"})
	appErr, ok := apperror.From(err)
	if !ok || appErr.HTTPStatus != http.StatusConflict {
		t.Fatalf("error=%v", err)
	}
}

func stringPointer(value string) *string { return &value }
