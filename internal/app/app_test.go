package app

import (
	"context"
	"testing"

	"github.com/gin-gonic/gin"

	"vblog-stage1-book-api/internal/ioc"
)

func TestRouteRegistrarsPreservesConfiguredOrder(t *testing.T) {
	// container 保存两个 testRegistrar；它们模拟业务模块向 App 注册路由的对象。
	container := ioc.New()
	first := &testRegistrar{name: "first"}
	second := &testRegistrar{name: "second"}
	if err := container.Register(ioc.NamespaceController, "first", first); err != nil {
		t.Fatal(err)
	}
	if err := container.Register(ioc.NamespaceController, "second", second); err != nil {
		t.Fatal(err)
	}

	application := &App{container: container}
	handlers, err := application.routeRegistrars("second", "first")
	if err != nil {
		t.Fatal(err)
	}
	if handlers[0] != second || handlers[1] != first {
		t.Fatal("route registrars did not preserve configured order")
	}
}

func TestRouteRegistrarsRejectsWrongControllerType(t *testing.T) {
	container := ioc.New()
	if err := container.Register(ioc.NamespaceController, "invalid", 42); err != nil {
		t.Fatal(err)
	}

	application := &App{container: container}
	if _, err := application.routeRegistrars("invalid"); err == nil {
		t.Fatal("expected RouteRegistrar type error")
	}
}

func TestCloseDestroysResourcesOnce(t *testing.T) {
	container := ioc.New()
	resource := &testResource{}
	if err := container.Register(ioc.NamespaceDefault, "resource", resource); err != nil {
		t.Fatal(err)
	}

	application := &App{container: container}
	if err := application.Close(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := application.Close(context.Background()); err != nil {
		t.Fatal(err)
	}
	if resource.destroyCalls != 1 {
		t.Fatalf("destroy calls = %d, want 1", resource.destroyCalls)
	}
}

type testRegistrar struct {
	name string
}

func (*testRegistrar) RegisterRoutes(gin.IRouter) {}

type testResource struct {
	destroyCalls int
}

func (r *testResource) Destroy(context.Context) error {
	r.destroyCalls++
	return nil
}
