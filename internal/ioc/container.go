package ioc

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"sync"
)

type Namespace string

const (
	NamespaceDefault    Namespace = "default"
	NamespaceAPI        Namespace = "api"
	NamespaceController Namespace = "controller"
)

type Initializer interface {
	Init(context.Context) error
}

type Destroyer interface {
	Destroy(context.Context) error
}

type registration struct {
	namespace Namespace
	name      string
	value     any
}

type Container struct {
	mu            sync.RWMutex
	objects       map[Namespace]map[string]any
	registrations []registration
	initialized   bool
	destroyed     bool
}

func New() *Container {
	return &Container{
		objects: make(map[Namespace]map[string]any),
	}
}

func (c *Container) Register(namespace Namespace, name string, value any) error {
	if name == "" {
		return errors.New("ioc object name is empty")
	}
	if value == nil || (reflect.ValueOf(value).Kind() == reflect.Ptr && reflect.ValueOf(value).IsNil()) {
		return fmt.Errorf("ioc object %s/%s is nil", namespace, name)
	}

	c.mu.Lock()
	defer c.mu.Unlock()
	if c.initialized {
		return errors.New("ioc container is already initialized")
	}
	items := c.objects[namespace]
	if items == nil {
		items = make(map[string]any)
		c.objects[namespace] = items
	}
	if _, exists := items[name]; exists {
		return fmt.Errorf("ioc object %s/%s already registered", namespace, name)
	}
	items[name] = value
	c.registrations = append(c.registrations, registration{
		namespace: namespace,
		name:      name,
		value:     value,
	})
	return nil
}

func (c *Container) Get(namespace Namespace, name string) (any, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	items := c.objects[namespace]
	if items == nil {
		return nil, false
	}
	value, ok := items[name]
	return value, ok
}

func GetAs[T any](c *Container, namespace Namespace, name string) (T, error) {
	var zero T
	value, ok := c.Get(namespace, name)
	if !ok {
		return zero, fmt.Errorf("ioc object %s/%s not found", namespace, name)
	}
	typed, ok := value.(T)
	if !ok {
		return zero, fmt.Errorf("ioc object %s/%s has type %T, want %T", namespace, name, value, zero)
	}
	return typed, nil
}

func (c *Container) Init(ctx context.Context) error {
	c.mu.Lock()
	if c.initialized {
		c.mu.Unlock()
		return errors.New("ioc container is already initialized")
	}
	registrations := append([]registration(nil), c.registrations...)
	c.initialized = true
	c.mu.Unlock()

	for _, item := range registrations {
		initializer, ok := item.value.(Initializer)
		if !ok {
			continue
		}
		if err := initializer.Init(ctx); err != nil {
			return fmt.Errorf("init ioc object %s/%s: %w", item.namespace, item.name, err)
		}
	}
	return nil
}

func (c *Container) Destroy(ctx context.Context) error {
	c.mu.Lock()
	if c.destroyed {
		c.mu.Unlock()
		return nil
	}
	registrations := append([]registration(nil), c.registrations...)
	c.destroyed = true
	c.mu.Unlock()

	var errs []error
	for i := len(registrations) - 1; i >= 0; i-- {
		item := registrations[i]
		destroyer, ok := item.value.(Destroyer)
		if !ok {
			continue
		}
		if err := destroyer.Destroy(ctx); err != nil {
			errs = append(errs, fmt.Errorf("destroy ioc object %s/%s: %w", item.namespace, item.name, err))
		}
	}
	return errors.Join(errs...)
}
