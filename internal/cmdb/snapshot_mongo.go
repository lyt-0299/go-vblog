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

type MongoSnapshotStore struct {
	collection mongoSnapshotCollection
}

func NewMongoSnapshotStore(collection mongoSnapshotCollection) *MongoSnapshotStore {
	return &MongoSnapshotStore{collection: collection}
}

// OpenMongoSnapshotStore owns the long-lived client. Call the returned close function during graceful shutdown.
func OpenMongoSnapshotStore(ctx context.Context, uri, database, collection string) (*MongoSnapshotStore, func(context.Context) error, error) {
	if strings.TrimSpace(uri) == "" || strings.TrimSpace(database) == "" || strings.TrimSpace(collection) == "" {
		return nil, nil, errors.New("mongo uri, database and collection are required")
	}
	client, err := mongo.Connect(options.Client().ApplyURI(uri))
	if err != nil {
		return nil, nil, fmt.Errorf("connect mongo: %w", err)
	}
	if err := client.Ping(ctx, readpref.Primary()); err != nil {
		_ = client.Disconnect(context.Background())
		return nil, nil, fmt.Errorf("ping mongo: %w", err)
	}
	coll := client.Database(database).Collection(collection)
	if _, err := coll.Indexes().CreateMany(ctx, mongoSnapshotIndexes()); err != nil {
		_ = client.Disconnect(context.Background())
		return nil, nil, fmt.Errorf("create mongo snapshot indexes: %w", err)
	}
	return NewMongoSnapshotStore(coll), client.Disconnect, nil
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
		return fmt.Errorf("upsert asset snapshot: %w", err)
	}
	return nil
}
