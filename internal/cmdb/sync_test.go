package cmdb

import (
	"context"
	"testing"
)

type fakeProvider struct {
	tokens []string
	calls  int
}

func (f *fakeProvider) Name() string                { return "fake" }
func (f *fakeProvider) Check(context.Context) error { return nil }
func (f *fakeProvider) ListHosts(_ context.Context, req PageRequest) (HostPage, error) {
	token := f.tokens[f.calls]
	f.calls++
	return HostPage{Items: []DiscoveredHost{{ExternalID: token + "-vm", Hostname: "web"}}, NextToken: token}, nil
}

type fakeSyncRepo struct {
	run   SyncRun
	hosts int
}

func (f *fakeSyncRepo) CreateHost(context.Context, *Host) error     { return nil }
func (f *fakeSyncRepo) CreateHosts(context.Context, []Host) error   { return nil }
func (f *fakeSyncRepo) GetHost(context.Context, uint) (Host, error) { return Host{}, nil }
func (f *fakeSyncRepo) ListHosts(context.Context, HostFilter) ([]Host, int64, error) {
	return nil, 0, nil
}
func (f *fakeSyncRepo) UpdateHost(context.Context, Host, uint, map[string]any, []AssetChange) (Host, error) {
	return Host{}, nil
}
func (f *fakeSyncRepo) UpsertDiscoveredHost(context.Context, DiscoveredHost) (bool, error) {
	f.hosts++
	return true, nil
}
func (f *fakeSyncRepo) CreateSyncRun(_ context.Context, run *SyncRun) error { run.ID = 1; return nil }
func (f *fakeSyncRepo) FinishSyncRun(_ context.Context, run *SyncRun) error { f.run = *run; return nil }

func TestSyncRejectsRepeatedToken(t *testing.T) {
	repo := &fakeSyncRepo{}
	provider := &fakeProvider{tokens: []string{"next", "next"}}
	run, err := NewSyncService(repo).Sync(context.Background(), provider, "acc", "cn")
	if err == nil || run.Status != "failed" {
		t.Fatalf("status=%s err=%v", run.Status, err)
	}
	if repo.hosts != 2 {
		t.Fatalf("hosts=%d", repo.hosts)
	}
}
