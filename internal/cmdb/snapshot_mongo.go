package cmdb

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"go.mongodb.org/mongo-driver/v2/mongo/readpref"
)

type AssetSnapshot struct {
	AssetKey  string         `bson:"asset_key"`
	Source    string         `bson:"source"`
	Payload   map[string]any `bson:"payload"`
	Observed  time.Time      `bson:"observed_at"`
	ExpiresAt time.Time      `bson:"expires_at"`
}

type mongoSnapshotCollection interface {
	UpdateOne(context.Context, any, any, ...options.Lister[options.UpdateOneOptions]) (*mongo.UpdateResult, error)
}

type mongoSnapshotCursor interface {
	Next(context.Context) bool
	Decode(any) error
	Err() error
	Close(context.Context) error
}

type mongoSnapshotFinder interface {
	Find(context.Context, any, ...options.Lister[options.FindOptions]) (mongoSnapshotCursor, error)
}

type mongoSnapshotPinger interface {
	Ping(context.Context, *readpref.ReadPref) error
}

type mongoCollectionAdapter struct{ collection *mongo.Collection }

func (a mongoCollectionAdapter) UpdateOne(ctx context.Context, filter, update any, opts ...options.Lister[options.UpdateOneOptions]) (*mongo.UpdateResult, error) {
	return a.collection.UpdateOne(ctx, filter, update, opts...)
}

func (a mongoCollectionAdapter) Find(ctx context.Context, filter any, opts ...options.Lister[options.FindOptions]) (mongoSnapshotCursor, error) {
	return a.collection.Find(ctx, filter, opts...)
}

type MongoSnapshotStore struct {
	collection mongoSnapshotCollection
	finder     mongoSnapshotFinder
	pinger     mongoSnapshotPinger
}

var ErrMongoSnapshotConflict = errors.New("mongo snapshot conflict")

type MongoSnapshotConfig struct {
	URI                    string
	Database               string
	Collection             string
	AppName                string
	ServerSelectionTimeout time.Duration
	ConnectTimeout         time.Duration
	PingTimeout            time.Duration
	IndexTimeout           time.Duration
}

func DefaultMongoSnapshotConfig() MongoSnapshotConfig {
	return MongoSnapshotConfig{
		AppName: "vblog-cmdb-snapshot", ServerSelectionTimeout: 3 * time.Second,
		ConnectTimeout: 3 * time.Second, PingTimeout: 2 * time.Second, IndexTimeout: 5 * time.Second,
	}
}

type SnapshotScanOptions struct {
	AfterAssetKey string
	Limit         int64
	Projection    bson.D
}

func NewMongoSnapshotStore(collection mongoSnapshotCollection) *MongoSnapshotStore {
	return &MongoSnapshotStore{collection: collection}
}

func newMongoSnapshotStore(collection mongoSnapshotCollection, finder mongoSnapshotFinder) *MongoSnapshotStore {
	return &MongoSnapshotStore{collection: collection, finder: finder}
}

// OpenMongoSnapshotStore owns the long-lived client. Call the returned close function during graceful shutdown.
func OpenMongoSnapshotStore(ctx context.Context, uri, database, collection string) (*MongoSnapshotStore, func(context.Context) error, error) {
	config := DefaultMongoSnapshotConfig()
	config.URI, config.Database, config.Collection = uri, database, collection
	return OpenMongoSnapshotStoreWithConfig(ctx, config)
}

func OpenMongoSnapshotStoreWithConfig(ctx context.Context, config MongoSnapshotConfig) (*MongoSnapshotStore, func(context.Context) error, error) {
	if err := validateMongoSnapshotConfig(config); err != nil {
		return nil, nil, err
	}
	clientOptions := options.Client().ApplyURI(config.URI).
		SetAppName(config.AppName).
		SetServerSelectionTimeout(config.ServerSelectionTimeout).
		SetConnectTimeout(config.ConnectTimeout)
	client, err := mongo.Connect(clientOptions)
	if err != nil {
		return nil, nil, fmt.Errorf("connect mongo: %w", err)
	}
	pingCtx, cancelPing := context.WithTimeout(ctx, config.PingTimeout)
	defer cancelPing()
	if err := client.Ping(pingCtx, readpref.Primary()); err != nil {
		_ = client.Disconnect(context.Background())
		return nil, nil, fmt.Errorf("ping mongo: %w", err)
	}
	coll := client.Database(config.Database).Collection(config.Collection)
	indexCtx, cancelIndex := context.WithTimeout(ctx, config.IndexTimeout)
	defer cancelIndex()
	if _, err := coll.Indexes().CreateMany(indexCtx, mongoSnapshotIndexes()); err != nil {
		_ = client.Disconnect(context.Background())
		return nil, nil, fmt.Errorf("create mongo snapshot indexes: %w", err)
	}
	adapter := mongoCollectionAdapter{collection: coll}
	store := newMongoSnapshotStore(adapter, adapter)
	store.pinger = client
	return store, client.Disconnect, nil
}

func validateMongoSnapshotConfig(config MongoSnapshotConfig) error {
	if strings.TrimSpace(config.URI) == "" || strings.TrimSpace(config.Database) == "" || strings.TrimSpace(config.Collection) == "" {
		return errors.New("mongo uri, database and collection are required")
	}
	if strings.TrimSpace(config.AppName) == "" {
		return errors.New("mongo app name is required for diagnostics")
	}
	if config.ServerSelectionTimeout <= 0 || config.ConnectTimeout <= 0 || config.PingTimeout <= 0 || config.IndexTimeout <= 0 {
		return errors.New("mongo server selection, connect, ping and index timeouts must be positive")
	}
	return nil
}

// Scan streams snapshots instead of loading the whole cursor into memory.
// The store owns cursor.Close; the caller owns ctx and the per-item callback.
func (s *MongoSnapshotStore) Scan(ctx context.Context, filter any, handle func(AssetSnapshot) error) (err error) {
	_, _, err = s.ScanPage(ctx, filter, SnapshotScanOptions{Limit: 500}, handle)
	return err
}

// ScanPage reads one bounded, stable page. The returned last key becomes the
// next checkpoint only after every item in this page was handled successfully.
func (s *MongoSnapshotStore) ScanPage(ctx context.Context, filter any, scan SnapshotScanOptions, handle func(AssetSnapshot) error) (lastKey string, count int, err error) {
	if s == nil || s.finder == nil || handle == nil {
		return "", 0, errors.New("mongo snapshot finder and handle callback are required")
	}
	if scan.Limit <= 0 || scan.Limit > 1000 {
		return "", 0, errors.New("mongo snapshot page limit must be between 1 and 1000")
	}
	if filter == nil {
		filter = bson.D{}
	}
	if strings.TrimSpace(scan.AfterAssetKey) != "" {
		filter = bson.D{{Key: "$and", Value: bson.A{filter, bson.D{{Key: "asset_key", Value: bson.D{{Key: "$gt", Value: scan.AfterAssetKey}}}}}}}
	}
	if len(scan.Projection) == 0 {
		scan.Projection = bson.D{{Key: "asset_key", Value: 1}, {Key: "source", Value: 1}, {Key: "payload", Value: 1}, {Key: "observed_at", Value: 1}, {Key: "expires_at", Value: 1}}
	}
	// Stable asset_key order makes LastKey a valid restart checkpoint.
	cursor, err := s.finder.Find(ctx, filter, options.Find().
		SetSort(bson.D{{Key: "asset_key", Value: 1}}).
		SetLimit(scan.Limit).
		SetProjection(scan.Projection))
	if err != nil {
		return "", 0, fmt.Errorf("find asset snapshots: %w", err)
	}
	defer func() {
		if closeErr := cursor.Close(context.Background()); closeErr != nil {
			err = errors.Join(err, fmt.Errorf("close asset snapshot cursor: %w", closeErr))
		}
	}()

	for cursor.Next(ctx) {
		var snapshot AssetSnapshot
		if err := cursor.Decode(&snapshot); err != nil {
			return "", count, fmt.Errorf("decode asset snapshot: %w", err)
		}
		if err := handle(snapshot); err != nil {
			return "", count, fmt.Errorf("handle asset snapshot %s/%s: %w", snapshot.Source, snapshot.AssetKey, err)
		}
		lastKey = snapshot.AssetKey
		count++
	}
	if err := cursor.Err(); err != nil {
		return "", count, fmt.Errorf("iterate asset snapshots after %q: %w", lastKey, err)
	}
	if err := ctx.Err(); err != nil {
		return "", count, fmt.Errorf("scan asset snapshots: %w", err)
	}
	return lastKey, count, nil
}

func (s *MongoSnapshotStore) Ready(ctx context.Context) error {
	if s == nil || s.pinger == nil {
		return errors.New("mongo snapshot readiness is not configured")
	}
	if err := s.pinger.Ping(ctx, readpref.Primary()); err != nil {
		return fmt.Errorf("mongo snapshot readiness: %w", err)
	}
	return nil
}

func mongoSnapshotIndexes() []mongo.IndexModel {
	return []mongo.IndexModel{
		{
			Keys:    bson.D{{Key: "asset_key", Value: 1}, {Key: "source", Value: 1}},
			Options: options.Index().SetName("uk_asset_source").SetUnique(true),
		},
		{
			Keys:    bson.D{{Key: "expires_at", Value: 1}},
			Options: options.Index().SetName("ttl_asset_snapshot").SetExpireAfterSeconds(0),
		},
	}
}

func (s *MongoSnapshotStore) Upsert(ctx context.Context, snapshot AssetSnapshot) error {
	if s == nil || s.collection == nil {
		return errors.New("mongo snapshot collection is required")
	}
	if strings.TrimSpace(snapshot.AssetKey) == "" || strings.TrimSpace(snapshot.Source) == "" {
		return errors.New("asset key and source are required")
	}
	if snapshot.Observed.IsZero() || snapshot.ExpiresAt.IsZero() || !snapshot.ExpiresAt.After(snapshot.Observed) {
		return errors.New("observed_at and a later expires_at are required")
	}
	filter := bson.D{{Key: "asset_key", Value: snapshot.AssetKey}, {Key: "source", Value: snapshot.Source}}
	update := bson.D{{Key: "$set", Value: snapshot}}
	_, err := s.collection.UpdateOne(ctx, filter, update, options.UpdateOne().SetUpsert(true))
	if err != nil {
		if mongo.IsDuplicateKeyError(err) {
			return fmt.Errorf("%w: %s/%s", ErrMongoSnapshotConflict, snapshot.Source, snapshot.AssetKey)
		}
		return fmt.Errorf("upsert asset snapshot: %w", err)
	}
	return nil
}
