package job

import (
	"errors"
	"fmt"
	"strings"
	"time"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

type KubernetesJobRequest struct {
	RunID          uint
	Namespace      string
	Image          string
	Args           []string
	ServiceAccount string
	Timeout        time.Duration
	CPULimit       string
	MemoryLimit    string
}

type KubernetesJobBuilder struct {
	allowedImagePrefixes []string
	maxTimeout           time.Duration
}

func NewKubernetesJobBuilder(allowedImagePrefixes []string, maxTimeout time.Duration) (*KubernetesJobBuilder, error) {
	if len(allowedImagePrefixes) == 0 || maxTimeout <= 0 {
		return nil, errors.New("allowed image prefixes and positive max timeout are required")
	}
	return &KubernetesJobBuilder{allowedImagePrefixes: append([]string(nil), allowedImagePrefixes...), maxTimeout: maxTimeout}, nil
}

func (b *KubernetesJobBuilder) Build(request KubernetesJobRequest) (batchv1.Job, error) {
	if request.RunID == 0 || request.Namespace == "" || request.ServiceAccount == "" {
		return batchv1.Job{}, errors.New("run id, namespace and service account are required")
	}
	if !b.imageAllowed(request.Image) {
		return batchv1.Job{}, fmt.Errorf("job image %q is not allowed", request.Image)
	}
	if len(request.Args) > 32 {
		return batchv1.Job{}, errors.New("job args exceed 32 items")
	}
	if request.Timeout <= 0 || request.Timeout > b.maxTimeout {
		request.Timeout = b.maxTimeout
	}
	cpu, err := resource.ParseQuantity(request.CPULimit)
	if err != nil {
		return batchv1.Job{}, fmt.Errorf("parse cpu limit: %w", err)
	}
	memory, err := resource.ParseQuantity(request.MemoryLimit)
	if err != nil {
		return batchv1.Job{}, fmt.Errorf("parse memory limit: %w", err)
	}
	backoffLimit := int32(0)
	deadline := int64(request.Timeout.Seconds())
	name := fmt.Sprintf("vblog-run-%d", request.RunID)
	return batchv1.Job{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: request.Namespace, Labels: map[string]string{"vblog.run_id": fmt.Sprint(request.RunID)}},
		Spec: batchv1.JobSpec{
			BackoffLimit:          &backoffLimit,
			ActiveDeadlineSeconds: &deadline,
			Template: corev1.PodTemplateSpec{
				ObjectMeta: metav1.ObjectMeta{Labels: map[string]string{"vblog.run_id": fmt.Sprint(request.RunID)}},
				Spec: corev1.PodSpec{
					RestartPolicy:      corev1.RestartPolicyNever,
					ServiceAccountName: request.ServiceAccount,
					Containers: []corev1.Container{{
						Name: "runner", Image: request.Image, Args: append([]string(nil), request.Args...),
						Resources: corev1.ResourceRequirements{Limits: corev1.ResourceList{corev1.ResourceCPU: cpu, corev1.ResourceMemory: memory}},
					}},
				},
			},
		},
	}, nil
}

func (b *KubernetesJobBuilder) imageAllowed(image string) bool {
	for _, prefix := range b.allowedImagePrefixes {
		if strings.HasPrefix(image, prefix) {
			return true
		}
	}
	return false
}
