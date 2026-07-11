package kube

import (
	"context"
	"testing"

	networkingv1 "k8s.io/api/networking/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/fake"
)

func TestReconcileIngressCreatesThenUpdates(t *testing.T) {
	client := fake.NewClientset()
	service := NewService(fakeClientProvider{client: client})
	desired := networkingv1.Ingress{ObjectMeta: metav1.ObjectMeta{Name: "vblog", Namespace: "prod"}}
	created, err := service.ReconcileIngress(context.Background(), 1, desired)
	if err != nil || created.Name != "vblog" {
		t.Fatalf("created=%+v err=%v", created, err)
	}
	desired.Annotations = map[string]string{"owner": "ops"}
	updated, err := service.ReconcileIngress(context.Background(), 1, desired)
	if err != nil || updated.Annotations["owner"] != "ops" {
		t.Fatalf("updated=%+v err=%v", updated, err)
	}
}
