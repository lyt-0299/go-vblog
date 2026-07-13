package kube

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"gorm.io/gorm"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"
	"os"
	"sync"
	"time"
)

type ClusterRepository interface {
	Get(context.Context, uint) (Cluster, error)
}
type GormClusterRepository struct{ db *gorm.DB }

func NewGormClusterRepository(db *gorm.DB) *GormClusterRepository {
	return &GormClusterRepository{db: db}
}
func (r *GormClusterRepository) Get(ctx context.Context, id uint) (Cluster, error) {
	var item Cluster
	err := r.db.WithContext(ctx).First(&item, id).Error
	return item, err
}

type CredentialProvider interface {
	Get(context.Context, string) ([]byte, string, error)
}
type EnvCredentialProvider struct{}

func (EnvCredentialProvider) Get(_ context.Context, ref string) ([]byte, string, error) {
	value := os.Getenv(ref)
	if value == "" {
		return nil, "", fmt.Errorf("credential environment %s is empty", ref)
	}
	if decoded, err := base64.StdEncoding.DecodeString(value); err == nil {
		digest := sha256.Sum256(decoded)
		return decoded, hex.EncodeToString(digest[:8]), nil
	}
	raw := []byte(value)
	digest := sha256.Sum256(raw)
	return raw, hex.EncodeToString(digest[:8]), nil
}

type ClientProvider interface {
	Client(context.Context, uint) (kubernetes.Interface, error)
}
type cachedClient struct {
	client    kubernetes.Interface
	version   string
	createdAt time.Time
}
type ClientFactory struct {
	clusters    ClusterRepository
	credentials CredentialProvider
	mu          sync.RWMutex
	cache       map[uint]cachedClient
}

func NewClientFactory(clusters ClusterRepository, credentials CredentialProvider) *ClientFactory {
	return &ClientFactory{clusters: clusters, credentials: credentials, cache: map[uint]cachedClient{}}
}
func (f *ClientFactory) Client(ctx context.Context, clusterID uint) (kubernetes.Interface, error) {
	cluster, err := f.clusters.Get(ctx, clusterID)
	if err != nil {
		return nil, fmt.Errorf("load cluster: %w", err)
	}
	raw, version, err := f.credentials.Get(ctx, cluster.CredentialRef)
	if err != nil {
		return nil, err
	}
	f.mu.RLock()
	cached, ok := f.cache[clusterID]
	f.mu.RUnlock()
	if ok && cached.version == version {
		return cached.client, nil
	}
	cfg, err := clientcmd.RESTConfigFromKubeConfig(raw)
	if err != nil {
		return nil, fmt.Errorf("parse kubeconfig: %w", err)
	}
	applyClientDefaults(cfg)
	client, err := kubernetes.NewForConfig(cfg)
	if err != nil {
		return nil, fmt.Errorf("create kubernetes client: %w", err)
	}
	f.mu.Lock()
	// 另一个 goroutine 可能在本次构建期间已经放入同版本 Client；优先复用先完成者。
	if existing, exists := f.cache[clusterID]; exists && existing.version == version {
		f.mu.Unlock()
		return existing.client, nil
	}
	f.cache[clusterID] = cachedClient{client: client, version: version, createdAt: time.Now().UTC()}
	f.mu.Unlock()
	return client, nil
}
func applyClientDefaults(cfg *rest.Config) {
	cfg.Timeout = 15 * time.Second
	cfg.QPS = 20
	cfg.Burst = 40
	cfg.UserAgent = "vblog-ops-platform"
}
func (f *ClientFactory) Invalidate(clusterID uint) {
	f.mu.Lock()
	delete(f.cache, clusterID)
	f.mu.Unlock()
}
