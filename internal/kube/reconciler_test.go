package kube

import (
	"context"
	"testing"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/fake"
)

func TestDeploymentImageReconcilerIsIdempotent(t *testing.T) {
	client := fake.NewClientset(&appsv1.Deployment{ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "prod"}, Spec: appsv1.DeploymentSpec{Template: corev1.PodTemplateSpec{Spec: corev1.PodSpec{Containers: []corev1.Container{{Name: "app", Image: "repo/web:v1"}}}}}})
	reconciler := NewDeploymentImageReconciler(client)
	desired := DesiredDeploymentImage{Namespace: "prod", Deployment: "web", Container: "app", Image: "repo/web:v2"}
	changed, _, err := reconciler.Reconcile(context.Background(), desired)
	if err != nil || !changed {
		t.Fatalf("changed=%v error=%v", changed, err)
	}
	changed, _, err = reconciler.Reconcile(context.Background(), desired)
	if err != nil || changed {
		t.Fatalf("second changed=%v error=%v", changed, err)
	}
}
