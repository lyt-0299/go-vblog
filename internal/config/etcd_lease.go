package config

import (
	"context"
	"errors"
	"fmt"
	"sync"

	clientv3 "go.etcd.io/etcd/client/v3"
)

type etcdLeaseClient interface {
	Grant(context.Context, int64) (*clientv3.LeaseGrantResponse, error)
	Put(context.Context, string, string, ...clientv3.OpOption) (*clientv3.PutResponse, error)
	KeepAlive(context.Context, clientv3.LeaseID) (<-chan *clientv3.LeaseKeepAliveResponse, error)
	Revoke(context.Context, clientv3.LeaseID) (*clientv3.LeaseRevokeResponse, error)
}

type EtcdRegistration struct {
	client  etcdLeaseClient
	lease   clientv3.LeaseID
	cancel  context.CancelFunc
	lost    chan error
	stopped chan struct{}
	once    sync.Once
}

// RegisterEtcdService attaches key to a Lease. The returned registration owns
// the KeepAlive context; the App must call Close during graceful shutdown.
func RegisterEtcdService(ctx context.Context, client etcdLeaseClient, key, value string, ttlSeconds int64) (*EtcdRegistration, error) {
	if client == nil || key == "" || value == "" || ttlSeconds <= 0 {
		return nil, errors.New("etcd client, key, value and positive ttl are required")
	}
	grant, err := client.Grant(ctx, ttlSeconds)
	if err != nil {
		return nil, fmt.Errorf("grant etcd service lease: %w", err)
	}
	if _, err := client.Put(ctx, key, value, clientv3.WithLease(grant.ID)); err != nil {
		_, _ = client.Revoke(context.Background(), grant.ID)
		return nil, fmt.Errorf("put etcd service registration: %w", err)
	}
	// ctx is the App lifetime context supplied during startup. Losing that
	// lifetime stops KeepAlive even if shutdown forgets to call Close.
	keepAliveCtx, cancel := context.WithCancel(ctx)
	responses, err := client.KeepAlive(keepAliveCtx, grant.ID)
	if err != nil {
		cancel()
		_, _ = client.Revoke(context.Background(), grant.ID)
		return nil, fmt.Errorf("start etcd lease keepalive: %w", err)
	}
	registration := &EtcdRegistration{client: client, lease: grant.ID, cancel: cancel, lost: make(chan error, 1), stopped: make(chan struct{})}
	go registration.observe(responses)
	return registration, nil
}

func (r *EtcdRegistration) Lost() <-chan error { return r.lost }

func (r *EtcdRegistration) observe(responses <-chan *clientv3.LeaseKeepAliveResponse) {
	defer close(r.lost)
	for {
		select {
		case <-r.stopped:
			return
		case response, ok := <-responses:
			if !ok {
				r.lost <- errors.New("etcd keepalive channel closed")
				return
			}
			if response == nil || response.TTL <= 0 {
				r.lost <- errors.New("etcd service lease expired")
				return
			}
		}
	}
}

func (r *EtcdRegistration) Close(ctx context.Context) error {
	var closeErr error
	r.once.Do(func() {
		close(r.stopped)
		r.cancel()
		if _, err := r.client.Revoke(ctx, r.lease); err != nil {
			closeErr = fmt.Errorf("revoke etcd service lease: %w", err)
		}
	})
	return closeErr
}
