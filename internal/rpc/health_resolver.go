package rpc

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/attributes"
	"google.golang.org/grpc/health"
	healthgrpc "google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/resolver"
	"google.golang.org/grpc/resolver/manual"
	"google.golang.org/grpc/serviceconfig"
)

type HealthLifecycle struct {
	server   *health.Server
	services []string
	once     sync.Once
}

// RegisterHealthLifecycle starts at NOT_SERVING. The App calls MarkServing only
// after DB/cache initialization, then MarkStopping before grpc.Server.Stop.
func RegisterHealthLifecycle(server grpc.ServiceRegistrar, serviceNames ...string) (*HealthLifecycle, error) {
	if server == nil {
		return nil, fmt.Errorf("grpc service registrar is required")
	}
	services := make([]string, 0, len(serviceNames)+1)
	services = append(services, "")
	for _, name := range serviceNames {
		name = strings.TrimSpace(name)
		if name == "" {
			return nil, fmt.Errorf("grpc health service name is required")
		}
		services = append(services, name)
	}
	healthServer := health.NewServer()
	healthgrpc.RegisterHealthServer(server, healthServer)
	for _, name := range services {
		healthServer.SetServingStatus(name, healthgrpc.HealthCheckResponse_NOT_SERVING)
	}
	return &HealthLifecycle{server: healthServer, services: services}, nil
}

func (h *HealthLifecycle) MarkServing() {
	for _, name := range h.services {
		h.server.SetServingStatus(name, healthgrpc.HealthCheckResponse_SERVING)
	}
}

func (h *HealthLifecycle) MarkStopping() {
	h.once.Do(func() {
		for _, name := range h.services {
			h.server.SetServingStatus(name, healthgrpc.HealthCheckResponse_NOT_SERVING)
		}
		h.server.Shutdown()
	})
}

func (h *HealthLifecycle) Server() *health.Server { return h.server }

// RegisterHealth exposes the standard gRPC health service and marks the named services SERVING.
// Call SetServingStatus(NOT_SERVING) before graceful shutdown so clients stop sending new RPCs.
func RegisterHealth(server grpc.ServiceRegistrar, serviceNames ...string) (*health.Server, error) {
	lifecycle, err := RegisterHealthLifecycle(server, serviceNames...)
	if err != nil {
		return nil, err
	}
	lifecycle.MarkServing()
	return lifecycle.Server(), nil
}

type RegistryAddress struct {
	Addr       string
	ServerName string
	Metadata   map[string]string
}

type RegistryUpdate struct {
	Addresses   []RegistryAddress
	Revision    int64
	CompactedAt int64
	Err         error
}

type AddressRegistry interface {
	Snapshot(context.Context, string) ([]RegistryAddress, int64, error)
	Watch(context.Context, string, int64) <-chan RegistryUpdate
}

type RegistryResolverBuilder struct {
	scheme        string
	registry      AddressRegistry
	retry         time.Duration
	serviceConfig string
}

func NewRegistryResolverBuilder(scheme string, registry AddressRegistry, serviceConfig string) (*RegistryResolverBuilder, error) {
	scheme = strings.TrimSpace(scheme)
	if scheme == "" || strings.ContainsAny(scheme, ":/") || registry == nil {
		return nil, errors.New("valid resolver scheme and registry are required")
	}
	return &RegistryResolverBuilder{scheme: scheme, registry: registry, retry: 200 * time.Millisecond, serviceConfig: serviceConfig}, nil
}

func (b *RegistryResolverBuilder) Scheme() string { return b.scheme }

func (b *RegistryResolverBuilder) Build(target resolver.Target, cc resolver.ClientConn, _ resolver.BuildOptions) (resolver.Resolver, error) {
	service := strings.TrimPrefix(target.Endpoint(), "/")
	if service == "" {
		return nil, errors.New("resolver target service is required")
	}
	ctx, cancel := context.WithCancel(context.Background())
	resolved := &registryResolver{ctx: ctx, cancel: cancel, registry: b.registry, cc: cc, service: service, retry: b.retry}
	if b.serviceConfig != "" {
		resolved.serviceConfig = cc.ParseServiceConfig(b.serviceConfig)
		if resolved.serviceConfig.Err != nil {
			cancel()
			return nil, fmt.Errorf("parse grpc service config: %w", resolved.serviceConfig.Err)
		}
	}
	go resolved.run()
	return resolved, nil
}

type registryResolver struct {
	ctx           context.Context
	cancel        context.CancelFunc
	registry      AddressRegistry
	cc            resolver.ClientConn
	service       string
	retry         time.Duration
	serviceConfig *serviceconfig.ParseResult
}

func (r *registryResolver) ResolveNow(resolver.ResolveNowOptions) {}
func (r *registryResolver) Close()                                { r.cancel() }

func (r *registryResolver) run() {
	addresses, revision, err := r.registry.Snapshot(r.ctx, r.service)
	publishNeeded := true
	for {
		if err != nil {
			r.cc.ReportError(fmt.Errorf("snapshot registry: %w", err))
			if !r.waitRetry() {
				return
			}
			addresses, revision, err = r.registry.Snapshot(r.ctx, r.service)
			publishNeeded = true
			continue
		}
		if publishNeeded {
			if err = r.publish(addresses); err != nil {
				r.cc.ReportError(err)
			}
			publishNeeded = false
		}

		compacted := false
		interrupted := false
		for update := range r.registry.Watch(r.ctx, r.service, revision+1) {
			if update.CompactedAt > 0 {
				compacted = true
				break
			}
			if update.Err != nil {
				r.cc.ReportError(fmt.Errorf("watch registry: %w", update.Err))
				interrupted = true
				break
			}
			addresses, revision = update.Addresses, update.Revision
			if err := r.publish(addresses); err != nil {
				r.cc.ReportError(err)
			}
		}
		if r.ctx.Err() != nil {
			return
		}
		if compacted {
			addresses, revision, err = r.registry.Snapshot(r.ctx, r.service)
			publishNeeded = true
			continue
		}
		if interrupted || !compacted {
			if !r.waitRetry() {
				return
			}
			// Resume from the last published revision; keep the last good address
			// set available while the registry transport is reconnecting.
			continue
		}
	}
}

func (r *registryResolver) publish(input []RegistryAddress) error {
	addresses, err := normalizeRegistryAddresses(input)
	if err != nil {
		return err
	}
	state := resolver.State{Addresses: addresses, ServiceConfig: r.serviceConfig}
	if err := r.cc.UpdateState(state); err != nil {
		return fmt.Errorf("publish registry addresses: %w", err)
	}
	return nil
}

func (r *registryResolver) waitRetry() bool {
	timer := time.NewTimer(r.retry)
	defer timer.Stop()
	select {
	case <-r.ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

func normalizeRegistryAddresses(input []RegistryAddress) ([]resolver.Address, error) {
	byKey := make(map[string]resolver.Address, len(input))
	for _, item := range input {
		item.Addr, item.ServerName = strings.TrimSpace(item.Addr), strings.TrimSpace(item.ServerName)
		if item.Addr == "" {
			return nil, errors.New("registry address is required")
		}
		var attrs *attributes.Attributes
		keys := make([]string, 0, len(item.Metadata))
		for key := range item.Metadata {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		for _, key := range keys {
			if attrs == nil {
				attrs = attributes.New(key, item.Metadata[key])
			} else {
				attrs = attrs.WithValue(key, item.Metadata[key])
			}
		}
		key := item.Addr + "\x00" + item.ServerName
		byKey[key] = resolver.Address{Addr: item.Addr, ServerName: item.ServerName, Attributes: attrs}
	}
	keys := make([]string, 0, len(byKey))
	for key := range byKey {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	result := make([]resolver.Address, 0, len(keys))
	for _, key := range keys {
		result = append(result, byKey[key])
	}
	return result, nil
}

// NewStaticResolver is a deterministic teaching resolver for a known address set.
// Production resolvers update the same State from DNS, etcd, Kubernetes or another control plane.
func NewStaticResolver(scheme string, addresses []string) (*manual.Resolver, string, error) {
	scheme = strings.TrimSpace(scheme)
	if scheme == "" || strings.ContainsAny(scheme, ":/") {
		return nil, "", fmt.Errorf("invalid resolver scheme")
	}
	resolved := make([]resolver.Address, 0, len(addresses))
	for _, address := range addresses {
		address = strings.TrimSpace(address)
		if address == "" {
			return nil, "", fmt.Errorf("resolver address is required")
		}
		resolved = append(resolved, resolver.Address{Addr: address})
	}
	if len(resolved) == 0 {
		return nil, "", fmt.Errorf("at least one resolver address is required")
	}
	builder := manual.NewBuilderWithScheme(scheme)
	builder.InitialState(resolver.State{Addresses: resolved})
	return builder, scheme + ":///service", nil
}
