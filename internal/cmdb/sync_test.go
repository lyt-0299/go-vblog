package cmdb

import (
	"context"
	"errors"
	"testing"
	"time"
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
	run               SyncRun
	hosts             int
	upsertErr         error
	finishErr         error
	finishHasDeadline bool
}

func (f *fakeSyncRepo) UpsertDiscoveredHost(context.Context, DiscoveredHost) (bool, error) {
	f.hosts++
	if f.upsertErr != nil {
		return false, f.upsertErr
	}
	return true, nil
}
func (f *fakeSyncRepo) CreateSyncRun(_ context.Context, run *SyncRun) error { run.ID = 1; return nil }
func (f *fakeSyncRepo) FinishSyncRun(ctx context.Context, run *SyncRun) error {
	_, f.finishHasDeadline = ctx.Deadline()
	f.run = *run
	return f.finishErr
}

func TestSyncRejectsRepeatedToken(t *testing.T) {
	repo := &fakeSyncRepo{}
	provider := &fakeProvider{tokens: []string{"next", "next"}}
	run, err := NewSyncService(repo).Sync(context.Background(), provider, "acc", "cn")
	if err == nil || run.Status != "partial" {
		t.Fatalf("status=%s err=%v", run.Status, err)
	}
	if repo.hosts != 2 {
		t.Fatalf("hosts=%d", repo.hosts)
	}
}

type onePageProvider struct {
	item    DiscoveredHost
	request PageRequest
}

func (*onePageProvider) Name() string                { return "cloud" }
func (*onePageProvider) Check(context.Context) error { return nil }
func (p *onePageProvider) ListHosts(_ context.Context, req PageRequest) (HostPage, error) {
	p.request = req
	return HostPage{Items: []DiscoveredHost{p.item}}, nil
}

type recordingSyncRepo struct {
	fakeSyncRepo
	item DiscoveredHost
}

func (r *recordingSyncRepo) UpsertDiscoveredHost(_ context.Context, item DiscoveredHost) (bool, error) {
	r.item = item
	return true, nil
}

func TestSyncPreservesProviderBoundaryAndCounters(t *testing.T) {
	seenAt := time.Date(2026, time.July, 14, 8, 0, 0, 0, time.UTC)
	provider := &onePageProvider{item: DiscoveredHost{
		Provider: "untrusted", Account: "untrusted", Region: "untrusted",
		ExternalID: "i-123", Hostname: "api-prod-01", SeenAt: seenAt,
	}}
	repo := &recordingSyncRepo{}
	run, err := NewSyncService(repo).Sync(context.Background(), provider, "account-a", "cn-east-1")
	if err != nil {
		t.Fatal(err)
	}
	if run.Status != "success" || run.Pages != 1 || run.Discovered != 1 || run.Created != 1 || run.Updated != 0 || run.Failed != 0 {
		t.Fatalf("run=%+v", run)
	}
	if repo.item.Provider != "cloud" || repo.item.Account != "account-a" || repo.item.Region != "cn-east-1" || repo.item.SeenAt != seenAt {
		t.Fatalf("provider item=%+v", repo.item)
	}
	if provider.request.Region != "cn-east-1" || provider.request.Token != "" || provider.request.Limit != 100 {
		t.Fatalf("page request=%+v", provider.request)
	}
}

func TestSyncMarksHostWriteFailureAsPartial(t *testing.T) {
	persistErr := errors.New("database unavailable")
	repo := &fakeSyncRepo{upsertErr: persistErr}
	provider := &onePageProvider{item: DiscoveredHost{ExternalID: "i-123", Hostname: "api-01"}}
	run, err := NewSyncService(repo).Sync(context.Background(), provider, "account-a", "cn-east-1")
	if !errors.Is(err, persistErr) || run.Status != "partial" || run.Failed != 1 {
		t.Fatalf("run=%+v err=%v", run, err)
	}
}

func TestSyncFinishUsesIndependentDeadline(t *testing.T) {
	repo := &fakeSyncRepo{}
	provider := &onePageProvider{item: DiscoveredHost{ExternalID: "i-123", Hostname: "api-01"}}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := NewSyncService(repo).Sync(ctx, provider, "account-a", "cn-east-1"); err != nil {
		t.Fatal(err)
	}
	if !repo.finishHasDeadline {
		t.Fatal("FinishSyncRun must receive an independent deadline")
	}
}

type failingProvider struct{ err error }

func (*failingProvider) Name() string                  { return "cloud" }
func (p *failingProvider) Check(context.Context) error { return p.err }
func (*failingProvider) ListHosts(context.Context, PageRequest) (HostPage, error) {
	return HostPage{}, nil
}

func TestSyncJoinsPrimaryAndFinishErrors(t *testing.T) {
	providerErr := errors.New("provider auth failed")
	finishErr := errors.New("sync run database failed")
	repo := &fakeSyncRepo{finishErr: finishErr}
	_, err := NewSyncService(repo).Sync(context.Background(), &failingProvider{err: providerErr}, "account-a", "cn-east-1")
	if !errors.Is(err, providerErr) || !errors.Is(err, finishErr) {
		t.Fatalf("joined error=%v", err)
	}
}
