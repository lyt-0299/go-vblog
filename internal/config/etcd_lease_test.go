package config

import (
	"context"
	"errors"
	"testing"
	"time"

	clientv3 "go.etcd.io/etcd/client/v3"
)

type fakeLeaseClient struct {
	leaseID   clientv3.LeaseID
	keepAlive chan *clientv3.LeaseKeepAliveResponse
	putErr    error
	revoked   []clientv3.LeaseID
}

func (f *fakeLeaseClient) Grant(context.Context, int64) (*clientv3.LeaseGrantResponse, error) {
	return &clientv3.LeaseGrantResponse{ID: f.leaseID}, nil
}
func (f *fakeLeaseClient) Put(context.Context, string, string, ...clientv3.OpOption) (*clientv3.PutResponse, error) {
	return &clientv3.PutResponse{}, f.putErr
}
func (f *fakeLeaseClient) KeepAlive(context.Context, clientv3.LeaseID) (<-chan *clientv3.LeaseKeepAliveResponse, error) {
	return f.keepAlive, nil
}
func (f *fakeLeaseClient) Revoke(_ context.Context, id clientv3.LeaseID) (*clientv3.LeaseRevokeResponse, error) {
	f.revoked = append(f.revoked, id)
	return &clientv3.LeaseRevokeResponse{}, nil
}

func TestEtcdRegistrationReportsLeaseLoss(t *testing.T) {
	client := &fakeLeaseClient{leaseID: 7, keepAlive: make(chan *clientv3.LeaseKeepAliveResponse, 1)}
	registration, err := RegisterEtcdService(context.Background(), client, "/services/agent/one", `{"addr":"10.0.0.8:9000"}`, 10)
	if err != nil {
		t.Fatal(err)
	}
	client.keepAlive <- &clientv3.LeaseKeepAliveResponse{ID: 7, TTL: 0}
	select {
	case lost := <-registration.Lost():
		if lost == nil {
			t.Fatal("expected lease loss reason")
		}
	case <-time.After(time.Second):
		t.Fatal("lease loss was not reported")
	}
}

func TestEtcdRegistrationCloseRevokesLeaseWithoutFalseLoss(t *testing.T) {
	client := &fakeLeaseClient{leaseID: 8, keepAlive: make(chan *clientv3.LeaseKeepAliveResponse)}
	registration, err := RegisterEtcdService(context.Background(), client, "/services/agent/two", `{"addr":"10.0.0.9:9000"}`, 10)
	if err != nil {
		t.Fatal(err)
	}
	if err := registration.Close(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(client.revoked) != 1 || client.revoked[0] != 8 {
		t.Fatalf("revoked=%v", client.revoked)
	}
	if lost, ok := <-registration.Lost(); ok || lost != nil {
		t.Fatalf("intentional close reported loss: ok=%v err=%v", ok, lost)
	}
}

func TestEtcdRegistrationRevokesLeaseWhenPutFails(t *testing.T) {
	putErr := errors.New("etcd unavailable")
	client := &fakeLeaseClient{leaseID: 9, keepAlive: make(chan *clientv3.LeaseKeepAliveResponse), putErr: putErr}
	_, err := RegisterEtcdService(context.Background(), client, "/services/agent/three", "value", 10)
	if !errors.Is(err, putErr) || len(client.revoked) != 1 {
		t.Fatalf("revoked=%v err=%v", client.revoked, err)
	}
}
