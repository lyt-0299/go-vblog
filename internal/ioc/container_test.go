package ioc

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
)

func TestContainerInitAndDestroyInReverseOrder(t *testing.T) {
	// container 是被测 IoC 容器；events 记录 Init/Destroy 的真实调用顺序。
	container := New()
	var events []string
	first := &lifecycleObject{name: "first", events: &events}
	second := &lifecycleObject{name: "second", events: &events}

	if err := container.Register(NamespaceDefault, "first", first); err != nil {
		t.Fatal(err)
	}
	if err := container.Register(NamespaceController, "second", second); err != nil {
		t.Fatal(err)
	}
	if err := container.Init(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := container.Destroy(context.Background()); err != nil {
		t.Fatal(err)
	}

	want := []string{"init:first", "init:second", "destroy:second", "destroy:first"}
	if !reflect.DeepEqual(events, want) {
		t.Fatalf("events = %#v, want %#v", events, want)
	}
}

func TestGetAsRejectsWrongType(t *testing.T) {
	container := New()
	if err := container.Register(NamespaceDefault, "answer", 42); err != nil {
		t.Fatal(err)
	}
	if _, err := GetAs[string](container, NamespaceDefault, "answer"); err == nil {
		t.Fatal("expected type assertion error")
	}
}

func TestContainerInitFailureStillAllowsReverseDestroy(t *testing.T) {
	container := New()
	var events []string
	first := &lifecycleObject{name: "first", events: &events}
	second := &lifecycleObject{
		name:    "second",
		events:  &events,
		initErr: errors.New("worker startup failed"),
	}

	if err := container.Register(NamespaceDefault, "first", first); err != nil {
		t.Fatal(err)
	}
	if err := container.Register(NamespaceController, "second", second); err != nil {
		t.Fatal(err)
	}

	err := container.Init(context.Background())
	if err == nil || !strings.Contains(err.Error(), "controller/second") {
		t.Fatalf("expected object key in init error, got %v", err)
	}
	if err := container.Destroy(context.Background()); err != nil {
		t.Fatal(err)
	}

	want := []string{"init:first", "init:second", "destroy:second", "destroy:first"}
	if !reflect.DeepEqual(events, want) {
		t.Fatalf("events = %#v, want %#v", events, want)
	}
}

func TestRegisterRejectsTypedNil(t *testing.T) {
	container := New()
	var object *lifecycleObject
	if err := container.Register(NamespaceDefault, "nil-object", object); err == nil {
		t.Fatal("expected typed nil registration error")
	}
}

func TestContainerCannotRestartAfterDestroy(t *testing.T) {
	container := New()
	if err := container.Destroy(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := container.Register(NamespaceDefault, "late", 1); err == nil {
		t.Fatal("expected register-after-destroy error")
	}
	if err := container.Init(context.Background()); err == nil {
		t.Fatal("expected init-after-destroy error")
	}
}

type lifecycleObject struct {
	name    string
	events  *[]string
	initErr error
}

func (o *lifecycleObject) Init(context.Context) error {
	*o.events = append(*o.events, "init:"+o.name)
	return o.initErr
}

func (o *lifecycleObject) Destroy(context.Context) error {
	*o.events = append(*o.events, "destroy:"+o.name)
	return nil
}
