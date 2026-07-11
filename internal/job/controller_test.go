package job

import (
	"context"
	"testing"
)

type noopReconciler struct{}

func (noopReconciler) Reconcile(context.Context, uint) error { return nil }

func TestControllerDeduplicatesPendingKey(t *testing.T) {
	controller := NewController(nil, noopReconciler{}, 2)
	if !controller.Enqueue(42) {
		t.Fatal("first enqueue rejected")
	}
	if controller.Enqueue(42) {
		t.Fatal("duplicate key entered queue")
	}
	if got := len(controller.queue); got != 1 {
		t.Fatalf("queue length=%d", got)
	}
}
