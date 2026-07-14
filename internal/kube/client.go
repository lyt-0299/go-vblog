// Package kube 演示运维平台与 Kubernetes API Server 之间的 Go 连接边界。
// stage10 只提供可测试的配置和 ClientFactory，还没有接入 HTTP 路由。
package kube

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"
)

const (
	defaultQPS       = 20
	defaultBurst     = 40
	defaultTimeout   = 15 * time.Second
	defaultUserAgent = "vblog-ops-platform/stage10"
)

// ClientOptions 是平台统一的 Kubernetes 客户端策略，而不是集群凭据。
// 一个 ClientFactory 只使用一份 options：普通请求和 logs/exec/watch 等长流
// 应分别创建 factory，不能让二者共用带 15 秒 Timeout 的 Clientset。
type ClientOptions struct {
	QPS                   float32
	Burst                 int
	RequestTimeout        time.Duration
	DisableRequestTimeout bool
	UserAgent             string
}

// RESTConfigFromKubeconfig 解析内存中的 kubeconfig。
// 运维平台可以从 Secret Manager 取出它，不需先落盘为临时文件。
func RESTConfigFromKubeconfig(raw []byte) (*rest.Config, error) {
	if len(raw) == 0 {
		return nil, fmt.Errorf("kubeconfig is empty")
	}
	config, err := clientcmd.RESTConfigFromKubeConfig(raw)
	if err != nil {
		return nil, fmt.Errorf("parse kubeconfig: %w", err)
	}
	return config, nil
}

// InClusterRESTConfig 显式读取 Pod 中挂载的 ServiceAccount 凭据。
// 它与外部 kubeconfig 是两条明确路径，不在配置缺失时悄悄回退到宿主集群。
func InClusterRESTConfig() (*rest.Config, error) {
	config, err := rest.InClusterConfig()
	if err != nil {
		return nil, fmt.Errorf("load in-cluster Kubernetes config: %w", err)
	}
	return config, nil
}

// PrepareRESTConfig 复制顶层 rest.Config，再写入当前客户端的连接策略。
// rest.CopyConfig 并非递归深拷贝；复制后仍不得并发修改嵌套认证、TLS、Transport 等值。
func PrepareRESTConfig(source *rest.Config, options ClientOptions) (*rest.Config, error) {
	if source == nil {
		return nil, fmt.Errorf("Kubernetes REST config is nil")
	}
	config := rest.CopyConfig(source)
	if strings.TrimSpace(config.Host) == "" {
		return nil, fmt.Errorf("Kubernetes API server is empty")
	}

	if options.QPS <= 0 {
		options.QPS = defaultQPS
	}
	if options.Burst <= 0 {
		options.Burst = defaultBurst
	}
	if options.RequestTimeout < 0 {
		return nil, fmt.Errorf("Kubernetes request timeout must not be negative")
	}
	if !options.DisableRequestTimeout && options.RequestTimeout == 0 {
		options.RequestTimeout = defaultTimeout
	}
	if strings.TrimSpace(options.UserAgent) == "" {
		options.UserAgent = defaultUserAgent
	}

	config.QPS = options.QPS
	config.Burst = options.Burst
	config.Timeout = options.RequestTimeout
	if options.DisableRequestTimeout {
		config.Timeout = 0
	}
	config.UserAgent = strings.TrimSpace(options.UserAgent)
	return config, nil
}

// NewClientset 只构造 HTTP 客户端和各 API Group 的 typed client，不会立即访问集群。
// 真正的 TLS、认证和网络错误会在第一次 Get/List 等请求时出现。
func NewClientset(source *rest.Config, options ClientOptions) (kubernetes.Interface, error) {
	config, err := PrepareRESTConfig(source, options)
	if err != nil {
		return nil, err
	}
	client, err := kubernetes.NewForConfig(config)
	if err != nil {
		return nil, fmt.Errorf("create Kubernetes clientset: %w", err)
	}
	return client, nil
}

// RESTConfigProvider 隐藏凭据从哪里来。version 必须在 CA/Token/证书变化时同步变化。
// 实现可以读 Secret Manager、数据库中的密文引用，或者返回 InClusterRESTConfig。
type RESTConfigProvider interface {
	Config(ctx context.Context, clusterID uint) (config *rest.Config, version string, err error)
}

type cachedClient struct {
	client  kubernetes.Interface
	version string
}

type clientBuilder func(*rest.Config, ClientOptions) (kubernetes.Interface, error)

// ClientFactory 按 clusterID 管理同一种连接策略下的多集群 Clientset。
// 缓存键的正确性不只依赖 clusterID，还依赖凭据版本。若同一进程同时需要
// 短请求和长流，应创建两个 options 不同的 ClientFactory，使二者拥有独立缓存。
type ClientFactory struct {
	provider RESTConfigProvider
	options  ClientOptions
	// build 是不导出的构造依赖。生产固定为 NewClientset，测试可注入 barrier，
	// 确定性验证多个 goroutine 同时穿过冷缓存后的二次检查。
	build clientBuilder

	mu      sync.RWMutex
	clients map[uint]cachedClient
}

func NewClientFactory(provider RESTConfigProvider, options ClientOptions) *ClientFactory {
	return &ClientFactory{
		provider: provider,
		options:  options,
		build:    NewClientset,
		clients:  make(map[uint]cachedClient),
	}
}

func (f *ClientFactory) Client(ctx context.Context, clusterID uint) (kubernetes.Interface, error) {
	if f == nil || f.provider == nil {
		return nil, fmt.Errorf("Kubernetes config provider is nil")
	}
	if clusterID == 0 {
		return nil, fmt.Errorf("cluster id is required")
	}
	config, version, err := f.provider.Config(ctx, clusterID)
	if err != nil {
		return nil, fmt.Errorf("load cluster %d config: %w", clusterID, err)
	}
	version = strings.TrimSpace(version)
	if version == "" {
		return nil, fmt.Errorf("cluster %d credential version is empty", clusterID)
	}

	f.mu.RLock()
	entry, ok := f.clients[clusterID]
	f.mu.RUnlock()
	if ok && entry.version == version {
		return entry.client, nil
	}

	build := f.build
	if build == nil {
		build = NewClientset
	}
	client, err := build(config, f.options)
	if err != nil {
		return nil, fmt.Errorf("build cluster %d client: %w", clusterID, err)
	}

	f.mu.Lock()
	defer f.mu.Unlock()
	// 构造 Clientset 期间另一 goroutine 可能先写入同版本；这时复用已存对象。
	if entry, ok = f.clients[clusterID]; ok && entry.version == version {
		return entry.client, nil
	}
	f.clients[clusterID] = cachedClient{client: client, version: version}
	return client, nil
}

// Invalidate 用于集群被删除或凭据主动轮换时主动驱逐缓存。
// 它不会关闭旧 transport，也不会取消在途请求；即使通知丢失，下次 Config
// 返回的新 version 也会阻止旧 Clientset 被后续 Client 调用继续命中。
func (f *ClientFactory) Invalidate(clusterID uint) {
	if f == nil {
		return
	}
	f.mu.Lock()
	delete(f.clients, clusterID)
	f.mu.Unlock()
}
