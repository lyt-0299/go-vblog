package cmdb

import (
	"context"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

type fakeMongoCollection struct {
	filter any
	update any
	upsert bool
}

func (f *fakeMongoCollection) UpdateOne(_ context.Context, filter, update any, opts ...options.Lister[options.UpdateOneOptions]) (*mongo.UpdateResult, error) {
	f.filter, f.update = filter, update
	var resolved options.UpdateOneOptions
	for _, opt := range opts {
		for _, apply := range opt.List() {
			if err := apply(&resolved); err != nil {
				return nil, err
			}
		}
	}
	f.upsert = resolved.Upsert != nil && *resolved.Upsert
	return &mongo.UpdateResult{MatchedCount: 1}, nil
}

func TestMongoSnapshotStoreUpsertUsesStableIdentity(t *testing.T) {
	collection := &fakeMongoCollection{}
	store := NewMongoSnapshotStore(collection)
	now := time.Now().UTC()
	err := store.Upsert(context.Background(), AssetSnapshot{
		AssetKey: "gitlab-project:7", Source: "gitlab", Payload: map[string]any{"name": "agent"},
		Observed: now, ExpiresAt: now.Add(24 * time.Hour),
	})
	if err != nil {
		t.Fatal(err)
	}
	filter, ok := collection.filter.(bson.D)
	if !ok || len(filter) != 2 || filter[0].Value != "gitlab-project:7" || !collection.upsert {
		t.Fatalf("filter=%#v upsert=%v update=%#v", collection.filter, collection.upsert, collection.update)
	}
}

func TestMongoSnapshotStoreRejectsInvalidTTL(t *testing.T) {
	now := time.Now().UTC()
	err := NewMongoSnapshotStore(&fakeMongoCollection{}).Upsert(context.Background(), AssetSnapshot{
		AssetKey: "host:1", Source: "manual", Observed: now, ExpiresAt: now,
	})
	if err == nil {
		t.Fatal("expected invalid ttl error")
	}
}

func TestMongoSnapshotIndexesIncludeIdentityAndTTL(t *testing.T) {
	indexes := mongoSnapshotIndexes()
	if len(indexes) != 2 {
		t.Fatalf("indexes=%d", len(indexes))
	}
	if indexes[0].Options == nil || indexes[1].Options == nil {
		t.Fatalf("missing index options: %#v", indexes)
	}
}
