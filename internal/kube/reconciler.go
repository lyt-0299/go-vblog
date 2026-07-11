package kube

import (
	"context"
	"fmt"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/util/retry"
)

// DesiredDeploymentImage 相当于控制器从自定义资源 Spec 读取出的最小期望状态。
type DesiredDeploymentImage struct {
	Namespace  string
	Deployment string
	Container  string
	Image      string
}

type DeploymentImageReconciler struct{ client kubernetes.Interface }

func NewDeploymentImageReconciler(client kubernetes.Interface) *DeploymentImageReconciler {
	return &DeploymentImageReconciler{client: client}
}

// Reconcile 每次重新读取最新 Deployment；重复调用在状态已经满足时不会再次 Update。
func (r *DeploymentImageReconciler) Reconcile(ctx context.Context, desired DesiredDeploymentImage) (changed bool, resourceVersion string, err error) {
	if desired.Namespace == "" || desired.Deployment == "" || desired.Container == "" || desired.Image == "" {
		return false, "", fmt.Errorf("incomplete deployment image desired state")
	}
	err = retry.RetryOnConflict(retry.DefaultBackoff, func() error {
		current, err := r.client.AppsV1().Deployments(desired.Namespace).Get(ctx, desired.Deployment, metav1.GetOptions{})
		if err != nil {
			return err
		}
		copy := current.DeepCopy()
		found := false
		for i := range copy.Spec.Template.Spec.Containers {
			container := &copy.Spec.Template.Spec.Containers[i]
			if container.Name != desired.Container {
				continue
			}
			found = true
			if container.Image == desired.Image {
				resourceVersion = current.ResourceVersion
				return nil
			}
			container.Image = desired.Image
			updated, err := r.client.AppsV1().Deployments(desired.Namespace).Update(ctx, copy, metav1.UpdateOptions{})
			if err == nil {
				changed = true
				resourceVersion = updated.ResourceVersion
			}
			return err
		}
		if !found {
			return fmt.Errorf("container %s not found", desired.Container)
		}
		return nil
	})
	return changed, resourceVersion, err
}
