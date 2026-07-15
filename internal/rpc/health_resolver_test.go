package rpc

import (
	"context"
	"net/url"
	"reflect"
	"sync"
	"testing"
	"time"

	"google.golang.org/grpc"
	healthgrpc "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/resolver"
)

func TestRegisterHealthTracksNamedService(t *testing.T) {
	server := grpc.NewServer()
	healthServer, err := RegisterHealth(server, "vblog.permission.v1.PermissionService")
	if err != nil {
		t.Fatal(err)
	}
	response, err := healthServer.Check(context.Background(), &healthgrpc.HealthCheckRequest{Service: "vblog.permission.v1.PermissionService"})
	if err != nil {
		t.Fatal(err)
	}
	if response.Status != healthgrpc.HealthCheckResponse_SERVING {
		t.Fatalf("unexpected health status: %s", response.Status)
	}
	healthServer.SetServingStatus("vblog.permission.v1.PermissionService", healthgrpc.HealthCheckResponse_NOT_SERVING)
	response, err = healthServer.Check(context.Background(), &healthgrpc.HealthCheckRequest{Service: "vblog.permission.v1.PermissionService"})
	if err != nil {
		t.Fatal(err)
	}
	if response.Status != healthgrpc.HealthCheckResponse_NOT_SERVING {
		t.Fatalf("unexpected shutdown status: %s", response.Status)
	}
}

func TestHealthLifecycleStartsNotServingAndStopsWatchers(t *testing.T) {
	server := grpc.NewServer()
	lifecycle, err := RegisterHealthLifecycle(server, "vblog.permission.v1.PermissionService")
	if err != nil {
		t.Fatal(err)
	}
	request := &healthgrpc.HealthCheckRequest{Service: "vblog.permission.v1.PermissionService"}
	response, err := lifecycle.Server().Check(context.Background(), request)
	if err != nil || response.Status != healthgrpc.HealthCheckResponse_NOT_SERVING {
		t.Fatalf("initial=%v err=%v", response, err)
	}
	lifecycle.MarkServing()
	response, _ = lifecycle.Server().Check(context.Background(), request)
	if response.Status != healthgrpc.HealthCheckResponse_SERVING {
		t.Fatalf("serving=%v", response.Status)
	}
	lifecycle.MarkStopping()
	response, _ = lifecycle.Server().Check(context.Background(), request)
	if response.Status != healthgrpc.HealthCheckResponse_NOT_SERVING {
		t.Fatalf("stopping=%v", response.Status)
	}
}

type recordingClientConn struct {
	resolver.ClientConn
	mu        sync.Mutex
	addresses []string
	updates   chan []string
	errors    chan error
}

func (c *recordingClientConn) UpdateState(state resolver.State) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.addresses = c.addresses[:0]
	for _, address := range state.Addresses {
		c.addresses = append(c.addresses, address.Addr)
	}
	if c.updates != nil {
		copyOfAddresses := append([]string(nil), c.addresses...)
		select {
		case c.updates <- copyOfAddresses:
		default:
		}
	}
	return nil
}

func (c *recordingClientConn) ReportError(err error) {
	if c.errors != nil {
		select {
		case c.errors <- err:
		default:
		}
	}
}

func TestNewStaticResolverPublishesCompleteAddressSet(t *testing.T) {
	builder, target, err := NewStaticResolver("vblog-static", []string{"10.0.0.11:18080", "10.0.0.12:18080"})
	if err != nil {
		t.Fatal(err)
	}
	clientConn := &recordingClientConn{}
	resolved, err := builder.Build(resolver.Target{}, clientConn, resolver.BuildOptions{})
	if err != nil {
		t.Fatal(err)
	}
	defer resolved.Close()
	if target != "vblog-static:///service" {
		t.Fatalf("unexpected target: %s", target)
	}
	want := []string{"10.0.0.11:18080", "10.0.0.12:18080"}
	if !reflect.DeepEqual(clientConn.addresses, want) {
		t.Fatalf("addresses=%v want=%v", clientConn.addresses, want)
	}
}

type fakeAddressRegistry struct {
	mu        sync.Mutex
	snapshots []RegistryUpdate
	watches   [][]RegistryUpdate
	revisions []int64
}

func (f *fakeAddressRegistry) Snapshot(context.Context, string) ([]RegistryAddress, int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	item := f.snapshots[0]
	f.snapshots = f.snapshots[1:]
	return item.Addresses, item.Revision, item.Err
}

func (f *fakeAddressRegistry) Watch(ctx context.Context, _ string, revision int64) <-chan RegistryUpdate {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.revisions = append(f.revisions, revision)
	if len(f.watches) == 0 {
		output := make(chan RegistryUpdate)
		go func() {
			<-ctx.Done()
			close(output)
		}()
		return output
	}
	items := f.watches[0]
	f.watches = f.watches[1:]
	output := make(chan RegistryUpdate, len(items))
	for _, item := range items {
		output <- item
	}
	close(output)
	return output
}

func TestRegistryResolverPublishesDeduplicatedUpdatesAndResumesRevision(t *testing.T) {
	registry := &fakeAddressRegistry{
		snapshots: []RegistryUpdate{{Addresses: []RegistryAddress{{Addr: "10.0.0.2:9000"}, {Addr: "10.0.0.1:9000"}, {Addr: "10.0.0.1:9000"}}, Revision: 10}},
		watches: [][]RegistryUpdate{
			{{Addresses: []RegistryAddress{{Addr: "10.0.0.2:9000"}}, Revision: 11}},
			{{Addresses: []RegistryAddress{{Addr: "10.0.0.3:9000"}}, Revision: 12}},
			{},
		},
	}
	builder, err := NewRegistryResolverBuilder("etcd-test", registry, "")
	if err != nil {
		t.Fatal(err)
	}
	builder.retry = time.Millisecond
	clientConn := &recordingClientConn{updates: make(chan []string, 4), errors: make(chan error, 4)}
	resolved, err := builder.Build(resolver.Target{URL: url.URL{Scheme: "etcd-test", Path: "/agent"}}, clientConn, resolver.BuildOptions{})
	if err != nil {
		t.Fatal(err)
	}
	defer resolved.Close()

	wantUpdates := [][]string{{"10.0.0.1:9000", "10.0.0.2:9000"}, {"10.0.0.2:9000"}, {"10.0.0.3:9000"}}
	for _, want := range wantUpdates {
		select {
		case got := <-clientConn.updates:
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("addresses=%v want=%v", got, want)
			}
		case <-time.After(time.Second):
			t.Fatalf("timed out waiting for %v", want)
		}
	}
	resolved.Close()
	time.Sleep(5 * time.Millisecond)
	registry.mu.Lock()
	revisions := append([]int64(nil), registry.revisions...)
	registry.mu.Unlock()
	if len(revisions) < 2 || revisions[0] != 11 || revisions[1] != 12 {
		t.Fatalf("watch revisions=%v", revisions)
	}
}

func TestRegistryResolverResnapshotsAfterCompaction(t *testing.T) {
	registry := &fakeAddressRegistry{
		snapshots: []RegistryUpdate{
			{Addresses: []RegistryAddress{{Addr: "10.0.0.1:9000"}}, Revision: 10},
			{Addresses: []RegistryAddress{{Addr: "10.0.0.9:9000"}}, Revision: 30},
		},
		watches: [][]RegistryUpdate{{{CompactedAt: 20}}, {}},
	}
	builder, _ := NewRegistryResolverBuilder("etcd-compact", registry, "")
	builder.retry = time.Millisecond
	clientConn := &recordingClientConn{updates: make(chan []string, 3), errors: make(chan error, 3)}
	resolved, err := builder.Build(resolver.Target{URL: url.URL{Scheme: "etcd-compact", Path: "/agent"}}, clientConn, resolver.BuildOptions{})
	if err != nil {
		t.Fatal(err)
	}
	defer resolved.Close()
	for _, want := range [][]string{{"10.0.0.1:9000"}, {"10.0.0.9:9000"}} {
		select {
		case got := <-clientConn.updates:
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("addresses=%v want=%v", got, want)
			}
		case <-time.After(time.Second):
			t.Fatalf("timed out waiting for %v", want)
		}
	}
}

func TestNewStaticResolverRejectsEmptyAddressSet(t *testing.T) {
	if _, _, err := NewStaticResolver("vblog-static", nil); err == nil {
		t.Fatal("expected validation error")
	}
}
