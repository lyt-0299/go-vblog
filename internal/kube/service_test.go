package kube

import (
	"context"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/kubernetes/fake"
	"testing"
)

func int32ptr(value int32) *int32 { return &value }

type fakeClientProvider struct{ client kubernetes.Interface }

func (f fakeClientProvider) Client(context.Context, uint) (kubernetes.Interface, error) {
	return f.client, nil
}

func TestDeploymentRolledOutRequiresObservedAndAvailableReplicas(t *testing.T) {
	item := &appsv1.Deployment{
		ObjectMeta: metav1.ObjectMeta{Generation: 3},
		Spec:       appsv1.DeploymentSpec{Replicas: int32ptr(2)},
		Status:     appsv1.DeploymentStatus{ObservedGeneration: 3, UpdatedReplicas: 2, AvailableReplicas: 2},
	}
	if !deploymentRolledOut(item) {
		t.Fatal("expected rollout to be complete")
	}
	item.Status.AvailableReplicas = 1
	item.Status.UnavailableReplicas = 1
	if deploymentRolledOut(item) {
		t.Fatal("unavailable replica must keep rollout pending")
	}
}
func TestListPodsUsesStableDTO(t *testing.T) {
	client := fake.NewClientset(&corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: "web-0", Namespace: "prod", UID: "uid-1", Labels: map[string]string{"app": "web"}}, Spec: corev1.PodSpec{NodeName: "node-1", Containers: []corev1.Container{{Name: "app", Image: "repo/web:v1"}}}, Status: corev1.PodStatus{Phase: corev1.PodRunning}})
	service := NewService(fakeClientProvider{client: client})
	page, err := service.ListPods(context.Background(), 1, "prod", "", "", 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Items) != 1 || page.Items[0].UID != "uid-1" || page.Items[0].Images[0] != "repo/web:v1" {
		t.Fatalf("unexpected page %#v", page)
	}
}
