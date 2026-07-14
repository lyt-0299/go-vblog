package kube

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
)

func TestRESTConfigFromKubeconfig(t *testing.T) {
	raw := []byte(`apiVersion: v1
kind: Config
clusters:
- name: demo
  cluster:
    server: https://kube.example.test
    certificate-authority-data: ZHVtbXk=
users:
- name: robot
  user:
    token: secret-token
contexts:
- name: demo
  context:
    cluster: demo
    user: robot
current-context: demo
`)
	config, err := RESTConfigFromKubeconfig(raw)
	if err != nil {
		t.Fatal(err)
	}
	if config.Host != "https://kube.example.test" || config.BearerToken != "secret-token" {
		t.Fatalf("unexpected config host=%q token-present=%v", config.Host, config.BearerToken != "")
	}
}

func TestPrepareRESTConfigCopiesAndDefaults(t *testing.T) {
	source := &rest.Config{Host: "https://kube.example.test"}
	prepared, err := PrepareRESTConfig(source, ClientOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if prepared == source {
		t.Fatal("expected an independent rest.Config copy")
	}
	if prepared.QPS != defaultQPS || prepared.Burst != defaultBurst || prepared.Timeout != defaultTimeout || prepared.UserAgent != defaultUserAgent {
		t.Fatalf("defaults were not applied: %#v", prepared)
	}
	if source.QPS != 0 || source.Burst != 0 || source.Timeout != 0 || source.UserAgent != "" {
		t.Fatalf("source config was mutated: %#v", source)
	}

	streaming, err := PrepareRESTConfig(source, ClientOptions{DisableRequestTimeout: true})
	if err != nil {
		t.Fatal(err)
	}
	if streaming.Timeout != 0 {
		t.Fatalf("streaming timeout=%s want=0", streaming.Timeout)
	}
}

func TestPrepareRESTConfigRejectsInvalidInput(t *testing.T) {
	tests := []struct {
		name    string
		config  *rest.Config
		options ClientOptions
	}{
		{name: "nil config", config: nil},
		{name: "empty host", config: &rest.Config{}},
		{
			name:    "negative timeout",
			config:  &rest.Config{Host: "https://kube.example.test"},
			options: ClientOptions{RequestTimeout: -time.Second},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := PrepareRESTConfig(tt.config, tt.options); err == nil {
				t.Fatal("expected invalid config to fail")
			}
		})
	}
}

func TestClientsetConnectsWithConfiguredIdentity(t *testing.T) {
	const token = "test-only-token"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/namespaces/default/pods" {
			http.NotFound(w, r)
			return
		}
		if got := r.Header.Get("Authorization"); got != "Bearer "+token {
			t.Errorf("Authorization=%q", got)
		}
		if got := r.Header.Get("User-Agent"); got != "vblog-stage10-test" {
			t.Errorf("User-Agent=%q", got)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprint(w, `{"apiVersion":"v1","kind":"PodList","metadata":{"resourceVersion":"7"},"items":[]}`)
	}))
	defer server.Close()

	client, err := NewClientset(&rest.Config{Host: server.URL, BearerToken: token}, ClientOptions{
		RequestTimeout: time.Second,
		UserAgent:      "vblog-stage10-test",
	})
	if err != nil {
		t.Fatal(err)
	}
	list, err := client.CoreV1().Pods("default").List(context.Background(), metav1.ListOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if list.ResourceVersion != "7" || len(list.Items) != 0 {
		t.Fatalf("unexpected list response: %#v", list)
	}
	// 这个编译期赋值证明 typed Clientset 返回 k8s.io/api 的 *PodList。
	// TypeMeta.Kind 是否保留不是 Clientset 的调用合同，不用它做断言。
	var decoded *corev1.PodList = list
	_ = decoded
}

func TestClientsetRequestFollowsContextDeadline(t *testing.T) {
	requestCanceled := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
		close(requestCanceled)
	}))
	defer server.Close()

	client, err := NewClientset(&rest.Config{Host: server.URL}, ClientOptions{RequestTimeout: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	_, err = client.CoreV1().Pods("default").List(ctx, metav1.ListOptions{})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("error=%v want context deadline", err)
	}

	select {
	case <-requestCanceled:
	case <-time.After(time.Second):
		t.Fatal("HTTP request was not canceled on the server")
	}
}

type fakeConfigProvider struct {
	config  *rest.Config
	version string
}

func (p *fakeConfigProvider) Config(context.Context, uint) (*rest.Config, string, error) {
	return p.config, p.version, nil
}

func TestClientFactoryCachesByCredentialVersion(t *testing.T) {
	provider := &fakeConfigProvider{config: &rest.Config{Host: "https://kube.example.test"}, version: "v1"}
	factory := NewClientFactory(provider, ClientOptions{})

	first, err := factory.Client(context.Background(), 9)
	if err != nil {
		t.Fatal(err)
	}
	second, err := factory.Client(context.Background(), 9)
	if err != nil {
		t.Fatal(err)
	}
	if first != second {
		t.Fatal("same credential version should reuse the clientset")
	}

	provider.version = "v2"
	third, err := factory.Client(context.Background(), 9)
	if err != nil {
		t.Fatal(err)
	}
	if third == first {
		t.Fatal("credential rotation must rebuild the clientset")
	}
}

func TestClientFactoryConcurrentCallsReuseOneClient(t *testing.T) {
	provider := &fakeConfigProvider{config: &rest.Config{Host: "https://kube.example.test"}, version: "v1"}
	factory := NewClientFactory(provider, ClientOptions{})

	const goroutines = 32
	// 所有 goroutine 在 builder 中集合后才一起放行，确保它们都已读到冷缓存，
	// 从而稳定覆盖“锁外构造 + 加锁后二次检查”，而不是碰巧顺序命中缓存。
	releaseBuilders := make(chan struct{})
	var buildersStarted atomic.Int32
	factory.build = func(config *rest.Config, options ClientOptions) (kubernetes.Interface, error) {
		if buildersStarted.Add(1) == goroutines {
			close(releaseBuilders)
		}
		<-releaseBuilders
		return NewClientset(config, options)
	}

	clients := make(chan any, goroutines)
	errs := make(chan error, goroutines)
	var wg sync.WaitGroup
	for i := 0; i < goroutines; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			client, err := factory.Client(context.Background(), 9)
			if err != nil {
				errs <- err
				return
			}
			clients <- client
		}()
	}
	wg.Wait()
	close(errs)
	close(clients)

	for err := range errs {
		t.Fatalf("concurrent Client failed: %v", err)
	}
	if got := buildersStarted.Load(); got != goroutines {
		t.Fatalf("builders started=%d want=%d", got, goroutines)
	}
	var first any
	for client := range clients {
		if first == nil {
			first = client
			continue
		}
		if client != first {
			t.Fatal("same credential version must converge on one cached clientset")
		}
	}
}

func TestClientFactoryInvalidateRebuildsClient(t *testing.T) {
	provider := &fakeConfigProvider{config: &rest.Config{Host: "https://kube.example.test"}, version: "v1"}
	factory := NewClientFactory(provider, ClientOptions{})

	first, err := factory.Client(context.Background(), 9)
	if err != nil {
		t.Fatal(err)
	}
	factory.Invalidate(9)
	second, err := factory.Client(context.Background(), 9)
	if err != nil {
		t.Fatal(err)
	}
	if first == second {
		t.Fatal("Invalidate must evict the cached clientset")
	}
}

type errorConfigProvider struct{ err error }

func (p errorConfigProvider) Config(context.Context, uint) (*rest.Config, string, error) {
	return nil, "", p.err
}

type switchingConfigProvider struct {
	mu      sync.RWMutex
	config  *rest.Config
	version string
	err     error
}

func (p *switchingConfigProvider) Config(context.Context, uint) (*rest.Config, string, error) {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.config, p.version, p.err
}

func (p *switchingConfigProvider) SetError(err error) {
	p.mu.Lock()
	p.err = err
	p.mu.Unlock()
}

func TestClientFactoryDoesNotHideProviderFailureBehindCache(t *testing.T) {
	provider := &switchingConfigProvider{
		config:  &rest.Config{Host: "https://kube.example.test"},
		version: "v1",
	}
	factory := NewClientFactory(provider, ClientOptions{})
	if _, err := factory.Client(context.Background(), 9); err != nil {
		t.Fatal(err)
	}

	provider.SetError(errors.New("vault unavailable"))
	if _, err := factory.Client(context.Background(), 9); err == nil {
		t.Fatal("provider failure must be returned even when an old client is cached")
	}
}

func TestClientFactoryRejectsInvalidInputAndProviderFailure(t *testing.T) {
	tests := []struct {
		name    string
		factory *ClientFactory
		cluster uint
	}{
		{name: "nil factory", factory: nil, cluster: 9},
		{name: "nil provider", factory: NewClientFactory(nil, ClientOptions{}), cluster: 9},
		{
			name:    "provider failure",
			factory: NewClientFactory(errorConfigProvider{err: errors.New("vault unavailable")}, ClientOptions{}),
			cluster: 9,
		},
		{
			name: "empty credential version",
			factory: NewClientFactory(&fakeConfigProvider{
				config: &rest.Config{Host: "https://kube.example.test"},
			}, ClientOptions{}),
			cluster: 9,
		},
		{
			name: "zero cluster id",
			factory: NewClientFactory(&fakeConfigProvider{
				config:  &rest.Config{Host: "https://kube.example.test"},
				version: "v1",
			}, ClientOptions{}),
			cluster: 0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := tt.factory.Client(context.Background(), tt.cluster); err == nil {
				t.Fatal("expected Client to reject invalid input")
			}
		})
	}
}
