package cmdb

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

type fakeMongoCursor struct {
	items      []AssetSnapshot
	position   int
	iterateErr error
	decodeErr  error
	closed     bool
}

func (f *fakeMongoCursor) Next(context.Context) bool {
	return f.position < len(f.items)
}
func (f *fakeMongoCursor) Decode(value any) error {
	if f.decodeErr != nil {
		return f.decodeErr
	}
	target := value.(*AssetSnapshot)
	*target = f.items[f.position]
	f.position++
	return nil
}
func (f *fakeMongoCursor) Err() error { return f.iterateErr }
func (f *fakeMongoCursor) Close(context.Context) error {
	f.closed = true
	return nil
}

type fakeMongoFinder struct {
	cursor  mongoSnapshotCursor
	err     error
	filter  any
	options options.FindOptions
}

func (f *fakeMongoFinder) Find(_ context.Context, filter any, opts ...options.Lister[options.FindOptions]) (mongoSnapshotCursor, error) {
	f.filter = filter
	for _, opt := range opts {
		for _, apply := range opt.List() {
			if err := apply(&f.options); err != nil {
				return nil, err
			}
		}
	}
	return f.cursor, f.err
}

type fakeMongoCollection struct {
	filter any
	update any
	upsert bool
	err    error
}

func (f *fakeMongoCollection) UpdateOne(_ context.Context, filter, update any, opts ...options.Lister[options.UpdateOneOptions]) (*mongo.UpdateResult, error) {
	if f.err != nil {
		return nil, f.err
	}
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

func TestMongoSnapshotStoreScanDecodesAndClosesCursor(t *testing.T) {
	cursor := &fakeMongoCursor{items: []AssetSnapshot{{AssetKey: "host:1"}, {AssetKey: "host:2"}}}
	finder := &fakeMongoFinder{cursor: cursor}
	store := newMongoSnapshotStore(&fakeMongoCollection{}, finder)
	var keys []string
	err := store.Scan(context.Background(), bson.D{}, func(snapshot AssetSnapshot) error {
		keys = append(keys, snapshot.AssetKey)
		return nil
	})
	if err != nil || !cursor.closed || !reflect.DeepEqual(keys, []string{"host:1", "host:2"}) {
		t.Fatalf("keys=%v closed=%v err=%v", keys, cursor.closed, err)
	}
}

func TestMongoSnapshotStoreScanReportsMidCursorFailure(t *testing.T) {
	middle := errors.New("connection reset after first batch")
	cursor := &fakeMongoCursor{items: []AssetSnapshot{{AssetKey: "host:1"}}, iterateErr: middle}
	store := newMongoSnapshotStore(&fakeMongoCollection{}, &fakeMongoFinder{cursor: cursor})
	err := store.Scan(context.Background(), bson.D{}, func(AssetSnapshot) error { return nil })
	if !errors.Is(err, middle) || !cursor.closed {
		t.Fatalf("closed=%v err=%v", cursor.closed, err)
	}
}

func TestMongoSnapshotStoreScanHonorsCanceledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	cursor := &fakeMongoCursor{}
	store := newMongoSnapshotStore(&fakeMongoCollection{}, &fakeMongoFinder{cursor: cursor})
	err := store.Scan(ctx, bson.D{}, func(AssetSnapshot) error { return nil })
	if !errors.Is(err, context.Canceled) || !cursor.closed {
		t.Fatalf("closed=%v err=%v", cursor.closed, err)
	}
}

func TestMongoSnapshotStoreScanPageUsesLimitProjectionAndCheckpoint(t *testing.T) {
	cursor := &fakeMongoCursor{items: []AssetSnapshot{{AssetKey: "host:11"}, {AssetKey: "host:12"}}}
	finder := &fakeMongoFinder{cursor: cursor}
	store := newMongoSnapshotStore(&fakeMongoCollection{}, finder)
	last, count, err := store.ScanPage(context.Background(), bson.D{{Key: "source", Value: "cmdb"}}, SnapshotScanOptions{
		AfterAssetKey: "host:10", Limit: 20, Projection: bson.D{{Key: "asset_key", Value: 1}},
	}, func(AssetSnapshot) error { return nil })
	if err != nil || last != "host:12" || count != 2 {
		t.Fatalf("last=%q count=%d err=%v", last, count, err)
	}
	if finder.options.Limit == nil || *finder.options.Limit != 20 || finder.options.Projection == nil || finder.options.Sort == nil {
		t.Fatalf("find options=%+v", finder.options)
	}
	if !reflect.DeepEqual(finder.filter, bson.D{{Key: "$and", Value: bson.A{bson.D{{Key: "source", Value: "cmdb"}}, bson.D{{Key: "asset_key", Value: bson.D{{Key: "$gt", Value: "host:10"}}}}}}}) {
		t.Fatalf("unexpected checkpoint filter: %#v", finder.filter)
	}
}

func TestMongoSnapshotStoreDoesNotAdvanceCheckpointOnMidCursorFailure(t *testing.T) {
	middle := errors.New("server closed cursor")
	cursor := &fakeMongoCursor{items: []AssetSnapshot{{AssetKey: "host:11"}}, iterateErr: middle}
	store := newMongoSnapshotStore(&fakeMongoCollection{}, &fakeMongoFinder{cursor: cursor})
	last, count, err := store.ScanPage(context.Background(), bson.D{}, SnapshotScanOptions{Limit: 20}, func(AssetSnapshot) error { return nil })
	if !errors.Is(err, middle) || last != "" || count != 1 {
		t.Fatalf("checkpoint must not advance on failed page: last=%q count=%d err=%v", last, count, err)
	}
}

func TestMongoSnapshotStoreMapsDuplicateKeyToConflict(t *testing.T) {
	collection := &fakeMongoCollection{err: mongo.WriteException{WriteErrors: mongo.WriteErrors{{Code: 11000, Message: "duplicate key"}}}}
	now := time.Now()
	err := NewMongoSnapshotStore(collection).Upsert(context.Background(), AssetSnapshot{
		AssetKey: "host:1", Source: "cmdb", Observed: now, ExpiresAt: now.Add(time.Hour),
	})
	if !errors.Is(err, ErrMongoSnapshotConflict) {
		t.Fatalf("expected stable conflict, got %v", err)
	}
}

func TestMongoSnapshotConfigRequiresIndependentTimeouts(t *testing.T) {
	config := DefaultMongoSnapshotConfig()
	config.URI, config.Database, config.Collection = "mongodb://127.0.0.1:27017", "vblog", "snapshots"
	if err := validateMongoSnapshotConfig(config); err != nil {
		t.Fatal(err)
	}
	config.PingTimeout = 0
	if err := validateMongoSnapshotConfig(config); err == nil {
		t.Fatal("expected zero ping timeout to fail startup validation")
	}
}
