package kube

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/labels"
	"k8s.io/apimachinery/pkg/util/validation"
	"k8s.io/apimachinery/pkg/util/wait"
	"k8s.io/client-go/util/retry"
	"time"
	"vblog-stage1-book-api/internal/pkg/apperror"
)

type Service struct {
	clients         ClientProvider
	rolloutInterval time.Duration
}

func NewService(clients ClientProvider) *Service {
	return &Service{clients: clients, rolloutInterval: 2 * time.Second}
}
func (s *Service) ListPods(ctx context.Context, clusterID uint, namespace, selector, continueToken string, limit int64) (PodPage, error) {
	if problems := validation.IsDNS1123Label(namespace); len(problems) > 0 {
		return PodPage{}, apperror.BadRequest("invalid namespace")
	}
	if selector != "" {
		if _, err := labels.Parse(selector); err != nil {
			return PodPage{}, apperror.BadRequest("invalid label selector")
		}
	}
	if limit <= 0 || limit > 200 {
		limit = 100
	}
	client, err := s.clients.Client(ctx, clusterID)
	if err != nil {
		return PodPage{}, apperror.Internal("connect cluster failed")
	}
	list, err := client.CoreV1().Pods(namespace).List(ctx, metav1.ListOptions{LabelSelector: selector, Limit: limit, Continue: continueToken})
	if err != nil {
		return PodPage{}, mapAPIError(err)
	}
	items := make([]PodResponse, 0, len(list.Items))
	for i := range list.Items {
		items = append(items, toPodResponse(&list.Items[i]))
	}
	return PodPage{Items: items, Continue: list.Continue, ResourceVersion: list.ResourceVersion}, nil
}
func toPodResponse(pod *corev1.Pod) PodResponse {
	ready := false
	for _, condition := range pod.Status.Conditions {
		if condition.Type == corev1.PodReady && condition.Status == corev1.ConditionTrue {
			ready = true
		}
	}
	var restarts int32
	images := make([]string, 0, len(pod.Spec.Containers))
	for _, container := range pod.Spec.Containers {
		images = append(images, container.Image)
	}
	for _, status := range pod.Status.ContainerStatuses {
		restarts += status.RestartCount
	}
	return PodResponse{Name: pod.Name, Namespace: pod.Namespace, UID: string(pod.UID), Node: pod.Spec.NodeName, Phase: string(pod.Status.Phase), Ready: ready, Restarts: restarts, Images: images, Labels: pod.Labels, CreatedAt: pod.CreationTimestamp.Time}
}
func (s *Service) StreamPodLogs(ctx context.Context, clusterID uint, namespace, pod, container string, tail int64) (io.ReadCloser, error) {
	if problems := validation.IsDNS1123Label(namespace); len(problems) > 0 {
		return nil, apperror.BadRequest("invalid namespace")
	}
	if problems := validation.IsDNS1123Subdomain(pod); len(problems) > 0 {
		return nil, apperror.BadRequest("invalid pod name")
	}
	if container != "" {
		if problems := validation.IsDNS1123Label(container); len(problems) > 0 {
			return nil, apperror.BadRequest("invalid container name")
		}
	}
	client, err := s.clients.Client(ctx, clusterID)
	if err != nil {
		return nil, apperror.Internal("connect cluster failed")
	}
	if tail <= 0 || tail > 5000 {
		tail = 500
	}
	stream, err := client.CoreV1().Pods(namespace).GetLogs(pod, &corev1.PodLogOptions{Container: container, TailLines: &tail}).Stream(ctx)
	if err != nil {
		return nil, mapAPIError(err)
	}
	return stream, nil
}
func (s *Service) UpdateDeploymentImage(ctx context.Context, clusterID uint, namespace, name, containerName, image string) (DeploymentImageResponse, error) {
	if problems := validation.IsDNS1123Label(namespace); len(problems) > 0 {
		return DeploymentImageResponse{}, apperror.BadRequest("invalid namespace")
	}
	if problems := validation.IsDNS1123Subdomain(name); len(problems) > 0 {
		return DeploymentImageResponse{}, apperror.BadRequest("invalid deployment name")
	}
	if problems := validation.IsDNS1123Label(containerName); len(problems) > 0 {
		return DeploymentImageResponse{}, apperror.BadRequest("invalid container name")
	}
	image = strings.TrimSpace(image)
	if image == "" || strings.ContainsAny(image, " \t\r\n") {
		return DeploymentImageResponse{}, apperror.BadRequest("invalid image")
	}
	client, err := s.clients.Client(ctx, clusterID)
	if err != nil {
		return DeploymentImageResponse{}, apperror.Internal("connect cluster failed")
	}
	var updated *appsv1.Deployment
	err = retry.RetryOnConflict(retry.DefaultBackoff, func() error {
		item, err := client.AppsV1().Deployments(namespace).Get(ctx, name, metav1.GetOptions{})
		if err != nil {
			return err
		}
		copy := item.DeepCopy()
		found := false
		for i := range copy.Spec.Template.Spec.Containers {
			if copy.Spec.Template.Spec.Containers[i].Name == containerName {
				copy.Spec.Template.Spec.Containers[i].Image = image
				found = true
				break
			}
		}
		if !found {
			return apperror.BadRequest("container not found")
		}
		updated, err = client.AppsV1().Deployments(namespace).Update(ctx, copy, metav1.UpdateOptions{})
		return err
	})
	if err != nil {
		return DeploymentImageResponse{}, mapAPIError(err)
	}
	return DeploymentImageResponse{
		Name:            updated.Name,
		Namespace:       updated.Namespace,
		Container:       containerName,
		Image:           image,
		Generation:      updated.Generation,
		ResourceVersion: updated.ResourceVersion,
	}, nil
}

func (s *Service) GetDeploymentImage(ctx context.Context, clusterID uint, namespace, name, containerName string) (string, error) {
	client, err := s.clients.Client(ctx, clusterID)
	if err != nil {
		return "", apperror.Internal("connect cluster failed")
	}
	item, err := client.AppsV1().Deployments(namespace).Get(ctx, name, metav1.GetOptions{})
	if err != nil {
		return "", mapAPIError(err)
	}
	for _, container := range item.Spec.Template.Spec.Containers {
		if container.Name == containerName {
			return container.Image, nil
		}
	}
	return "", apperror.BadRequest("container not found")
}

func (s *Service) WaitDeploymentRollout(ctx context.Context, clusterID uint, namespace, name string) error {
	client, err := s.clients.Client(ctx, clusterID)
	if err != nil {
		return apperror.Internal("connect cluster failed")
	}
	err = wait.PollUntilContextCancel(ctx, s.rolloutInterval, true, func(ctx context.Context) (bool, error) {
		item, getErr := client.AppsV1().Deployments(namespace).Get(ctx, name, metav1.GetOptions{})
		if getErr != nil {
			return false, getErr
		}
		return deploymentRolledOut(item), nil
	})
	if err != nil {
		return fmt.Errorf("wait deployment rollout: %w", err)
	}
	return nil
}

func deploymentRolledOut(item *appsv1.Deployment) bool {
	desired := int32(1)
	if item.Spec.Replicas != nil {
		desired = *item.Spec.Replicas
	}
	return item.Status.ObservedGeneration >= item.Generation &&
		item.Status.UpdatedReplicas == desired &&
		item.Status.AvailableReplicas == desired &&
		item.Status.UnavailableReplicas == 0
}
func mapAPIError(err error) error {
	var appErr *apperror.Error
	if errors.As(err, &appErr) {
		return err
	}
	switch {
	case apierrors.IsNotFound(err):
		return apperror.NotFound("kubernetes resource not found")
	case apierrors.IsForbidden(err):
		return apperror.Forbidden("kubernetes API forbidden")
	case apierrors.IsUnauthorized(err):
		return apperror.Unauthorized("kubernetes credential rejected")
	case apierrors.IsConflict(err):
		return apperror.Conflict("kubernetes resource changed, retry")
	case apierrors.IsTooManyRequests(err):
		return apperror.New(429, 42900, "kubernetes API rate limited")
	case apierrors.IsInvalid(err):
		return apperror.BadRequest("kubernetes object is invalid")
	default:
		return apperror.Internal(fmt.Sprintf("kubernetes API failed: %v", err))
	}
}
