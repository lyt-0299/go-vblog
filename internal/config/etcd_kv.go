package config

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	clientv3 "go.etcd.io/etcd/client/v3"
)

type VersionedEtcdPayload struct {
	SchemaVersion int             `json:"schema_version"`
	Data          json.RawMessage `json:"data"`
}

type EtcdValue struct {
	Key            string
	Payload        VersionedEtcdPayload
	Revision       int64
	CreateRevision int64
	ModRevision    int64
	Version        int64
	Lease          clientv3.LeaseID
}

type etcdKVBackend interface {
	Put(context.Context, string, string) (int64, error)
	Get(context.Context, string, bool) ([]EtcdValue, int64, error)
	Delete(context.Context, string, bool) (int64, int64, error)
	CompareAndPut(context.Context, string, int64, string) (bool, int64, error)
}

type realEtcdKVBackend struct{ client *clientv3.Client }

func (b realEtcdKVBackend) Put(ctx context.Context, key, value string) (int64, error) {
	response, err := b.client.Put(ctx, key, value)
	if err != nil {
		return 0, err
	}
	return response.Header.Revision, nil
}

func (b realEtcdKVBackend) Get(ctx context.Context, key string, prefix bool) ([]EtcdValue, int64, error) {
	options := []clientv3.OpOption{}
	if prefix {
		options = append(options, clientv3.WithPrefix())
	}
	response, err := b.client.Get(ctx, key, options...)
	if err != nil {
		return nil, 0, err
	}
	values := make([]EtcdValue, 0, len(response.Kvs))
	for _, kv := range response.Kvs {
		var payload VersionedEtcdPayload
		if err := json.Unmarshal(kv.Value, &payload); err != nil {
			return nil, response.Header.Revision, fmt.Errorf("decode etcd value %q: %w", string(kv.Key), err)
		}
		values = append(values, EtcdValue{
			Key: string(kv.Key), Payload: payload, Revision: response.Header.Revision,
			CreateRevision: kv.CreateRevision, ModRevision: kv.ModRevision, Version: kv.Version, Lease: clientv3.LeaseID(kv.Lease),
		})
	}
	return values, response.Header.Revision, nil
}

func (b realEtcdKVBackend) Delete(ctx context.Context, key string, prefix bool) (int64, int64, error) {
	options := []clientv3.OpOption{}
	if prefix {
		options = append(options, clientv3.WithPrefix())
	}
	response, err := b.client.Delete(ctx, key, options...)
	if err != nil {
		return 0, 0, err
	}
	return response.Deleted, response.Header.Revision, nil
}

func (b realEtcdKVBackend) CompareAndPut(ctx context.Context, key string, expectedModRevision int64, value string) (bool, int64, error) {
	comparison := clientv3.Compare(clientv3.ModRevision(key), "=", expectedModRevision)
	if expectedModRevision == 0 {
		comparison = clientv3.Compare(clientv3.CreateRevision(key), "=", 0)
	}
	response, err := b.client.Txn(ctx).If(comparison).Then(clientv3.OpPut(key, value)).Commit()
	if err != nil {
		return false, 0, err
	}
	return response.Succeeded, response.Header.Revision, nil
}

type EtcdKVStore struct {
	backend etcdKVBackend
	timeout time.Duration
}

func NewEtcdKVStore(client *clientv3.Client, timeout time.Duration) (*EtcdKVStore, error) {
	if client == nil {
		return nil, errors.New("etcd client is required")
	}
	return newEtcdKVStore(realEtcdKVBackend{client: client}, timeout)
}

func newEtcdKVStore(backend etcdKVBackend, timeout time.Duration) (*EtcdKVStore, error) {
	if backend == nil || timeout <= 0 {
		return nil, errors.New("etcd KV backend and positive operation timeout are required")
	}
	return &EtcdKVStore{backend: backend, timeout: timeout}, nil
}

func (s *EtcdKVStore) Put(ctx context.Context, key string, schemaVersion int, data any) (int64, error) {
	encoded, err := encodeEtcdPayload(key, schemaVersion, data)
	if err != nil {
		return 0, err
	}
	operationCtx, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()
	revision, err := s.backend.Put(operationCtx, key, string(encoded))
	if err != nil {
		return 0, fmt.Errorf("put etcd key %q: %w", key, err)
	}
	return revision, nil
}

func (s *EtcdKVStore) Get(ctx context.Context, key string) (EtcdValue, error) {
	values, _, err := s.get(ctx, key, false)
	if err != nil {
		return EtcdValue{}, err
	}
	if len(values) == 0 {
		return EtcdValue{}, fmt.Errorf("etcd key %q not found", key)
	}
	return values[0], nil
}

func (s *EtcdKVStore) ListPrefix(ctx context.Context, prefix string) ([]EtcdValue, int64, error) {
	return s.get(ctx, prefix, true)
}

func (s *EtcdKVStore) get(ctx context.Context, key string, prefix bool) ([]EtcdValue, int64, error) {
	if strings.TrimSpace(key) == "" {
		return nil, 0, errors.New("etcd key or prefix is required")
	}
	operationCtx, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()
	values, revision, err := s.backend.Get(operationCtx, key, prefix)
	if err != nil {
		return nil, 0, fmt.Errorf("get etcd key %q: %w", key, err)
	}
	return values, revision, nil
}

func (s *EtcdKVStore) Delete(ctx context.Context, key string, prefix bool) (int64, int64, error) {
	if strings.TrimSpace(key) == "" {
		return 0, 0, errors.New("etcd key or prefix is required")
	}
	operationCtx, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()
	deleted, revision, err := s.backend.Delete(operationCtx, key, prefix)
	if err != nil {
		return 0, 0, fmt.Errorf("delete etcd key %q: %w", key, err)
	}
	return deleted, revision, nil
}

func (s *EtcdKVStore) CompareAndPut(ctx context.Context, key string, expectedModRevision int64, schemaVersion int, data any) (bool, int64, error) {
	encoded, err := encodeEtcdPayload(key, schemaVersion, data)
	if err != nil {
		return false, 0, err
	}
	operationCtx, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()
	succeeded, revision, err := s.backend.CompareAndPut(operationCtx, key, expectedModRevision, string(encoded))
	if err != nil {
		return false, 0, fmt.Errorf("compare and put etcd key %q: %w", key, err)
	}
	return succeeded, revision, nil
}

func encodeEtcdPayload(key string, schemaVersion int, data any) ([]byte, error) {
	if !strings.HasPrefix(strings.TrimSpace(key), "/vblog/") {
		return nil, errors.New("etcd key must use stable /vblog/ prefix")
	}
	if schemaVersion <= 0 {
		return nil, errors.New("positive etcd value schema version is required")
	}
	raw, err := json.Marshal(data)
	if err != nil {
		return nil, fmt.Errorf("encode etcd data: %w", err)
	}
	encoded, err := json.Marshal(VersionedEtcdPayload{SchemaVersion: schemaVersion, Data: raw})
	if err != nil {
		return nil, fmt.Errorf("encode versioned etcd payload: %w", err)
	}
	return encoded, nil
}
