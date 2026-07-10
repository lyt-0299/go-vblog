package ioc

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"sync"
)

// Namespace 为容器对象提供第一层分类。
type Namespace string

const (
	NamespaceDefault    Namespace = "default"
	NamespaceAPI        Namespace = "api"
	NamespaceController Namespace = "controller"
)

// Initializer 由需要显式初始化的组件实现。
type Initializer interface {
	Init(context.Context) error
}

// Destroyer 由需要在退出时释放资源的组件实现。
type Destroyer interface {
	Destroy(context.Context) error
}

type registration struct {
	namespace Namespace
	name      string
	value     any
}

// Container 保存具名对象，并管理可选的初始化和销毁生命周期。
type Container struct {
	mu            sync.RWMutex
	objects       map[Namespace]map[string]any
	registrations []registration
	initialized   bool
	destroyed     bool
}

// New 创建一个尚未初始化的空容器。
func New() *Container {
	return &Container{
		objects: make(map[Namespace]map[string]any),
	}
}

// Register 在容器初始化前注册一个具名对象。
func (c *Container) Register(namespace Namespace, name string, value any) error {
	if namespace == "" {
		return errors.New("ioc namespace is empty")
	}
	if name == "" {
		return errors.New("ioc object name is empty")
	}
	if isNil(value) {
		return fmt.Errorf("ioc object %s/%s is nil", namespace, name)
	}

	c.mu.Lock()
	defer c.mu.Unlock()
	if c.destroyed {
		return errors.New("ioc container is already destroyed")
	}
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

// Get 按 namespace 和 name 查找对象，具体类型由调用方断言。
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

// GetAs 在 Get 的基础上完成泛型类型断言。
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

// Init 按注册顺序初始化实现了 Initializer 的对象。
func (c *Container) Init(ctx context.Context) error {
	c.mu.Lock()
	if c.destroyed {
		c.mu.Unlock()
		return errors.New("ioc container is already destroyed")
	}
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

// Destroy 按注册顺序的反方向释放实现了 Destroyer 的对象。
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

func isNil(value any) bool {
	if value == nil {
		return true
	}
	reflected := reflect.ValueOf(value)
	switch reflected.Kind() {
	case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map, reflect.Ptr, reflect.Slice:
		return reflected.IsNil()
	default:
		return false
	}
}
