package config

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"
)

type fakeEtcdKVBackend struct {
	value       string
	modRevision int64
	revision    int64
	deleted     bool
	err         error
}

func (f *fakeEtcdKVBackend) Put(_ context.Context, _ string, stringValue string) (int64, error) {
	if f.err != nil {
		return 0, f.err
	}
	f.value, f.modRevision = stringValue, f.modRevision+1
	f.revision++
	return f.revision, nil
}
func (f *fakeEtcdKVBackend) Get(_ context.Context, key string, _ bool) ([]EtcdValue, int64, error) {
	if f.err != nil {
		return nil, 0, f.err
	}
	if f.deleted || f.value == "" {
		return nil, f.revision, nil
	}
	var payload VersionedEtcdPayload
	if err := json.Unmarshal([]byte(f.value), &payload); err != nil {
		return nil, 0, err
	}
	return []EtcdValue{{Key: key, Payload: payload, Revision: f.revision, CreateRevision: 1, ModRevision: f.modRevision, Version: f.modRevision}}, f.revision, nil
}
func (f *fakeEtcdKVBackend) Delete(_ context.Context, _ string, _ bool) (int64, int64, error) {
	if f.err != nil {
		return 0, 0, f.err
	}
	f.deleted, f.revision = true, f.revision+1
	return 1, f.revision, nil
}
func (f *fakeEtcdKVBackend) CompareAndPut(_ context.Context, _ string, expected int64, value string) (bool, int64, error) {
	if f.err != nil {
		return false, 0, f.err
	}
	if expected != f.modRevision {
		return false, f.revision, nil
	}
	f.value, f.modRevision, f.revision = value, f.modRevision+1, f.revision+1
	return true, f.revision, nil
}

func TestEtcdKVStorePutGetCASAndDelete(t *testing.T) {
	backend := &fakeEtcdKVBackend{}
	store, err := newEtcdKVStore(backend, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Put(context.Background(), "/vblog/routes/prod/api", 1, map[string]any{"host": "api.example.com"}); err != nil {
		t.Fatal(err)
	}
	current, err := store.Get(context.Background(), "/vblog/routes/prod/api")
	if err != nil || current.Payload.SchemaVersion != 1 || current.ModRevision != 1 {
		t.Fatalf("current=%+v err=%v", current, err)
	}
	if ok, _, err := store.CompareAndPut(context.Background(), current.Key, current.ModRevision+1, 2, map[string]any{"host": "wrong"}); err != nil || ok {
		t.Fatalf("stale CAS should fail without overwriting: ok=%v err=%v", ok, err)
	}
	if ok, _, err := store.CompareAndPut(context.Background(), current.Key, current.ModRevision, 2, map[string]any{"host": "api-v2.example.com"}); err != nil || !ok {
		t.Fatalf("fresh CAS should succeed: ok=%v err=%v", ok, err)
	}
	if deleted, _, err := store.Delete(context.Background(), current.Key, false); err != nil || deleted != 1 {
		t.Fatalf("deleted=%d err=%v", deleted, err)
	}
}

func TestEtcdKVStoreRequiresStablePrefixVersionAndDeadline(t *testing.T) {
	backend := &fakeEtcdKVBackend{err: context.DeadlineExceeded}
	store, _ := newEtcdKVStore(backend, time.Millisecond)
	if _, err := store.Put(context.Background(), "/other/key", 1, map[string]string{"x": "y"}); err == nil {
		t.Fatal("expected stable prefix validation")
	}
	if _, err := store.Put(context.Background(), "/vblog/key", 0, map[string]string{"x": "y"}); err == nil {
		t.Fatal("expected schema version validation")
	}
	_, err := store.Put(context.Background(), "/vblog/key", 1, map[string]string{"x": "y"})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected deadline classification, got %v", err)
	}
}

func TestEtcdClientConfigRequiresCompleteCredentialsAndTLSIdentity(t *testing.T) {
	if _, err := OpenEtcdClient(EtcdClientConfig{Endpoints: []string{"127.0.0.1:2379"}, DialTimeout: time.Second, Username: "ops"}); err == nil {
		t.Fatal("expected incomplete username/password error")
	}
	if _, err := BuildEtcdTLSConfig(EtcdTLSFiles{CAFile: "ca.pem"}); err == nil {
		t.Fatal("expected ServerName validation before reading certificate")
	}
	if _, err := BuildEtcdTLSConfig(EtcdTLSFiles{}); err != nil {
		t.Fatalf("TLS is optional for an explicit local experiment: %v", err)
	}
}
