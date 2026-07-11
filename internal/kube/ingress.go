package kube

import (
	"context"
	"errors"

	networkingv1 "k8s.io/api/networking/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/util/retry"
	"vblog-stage1-book-api/internal/pkg/apperror"
)

func (s *Service) ReconcileIngress(ctx context.Context, clusterID uint, desired networkingv1.Ingress) (networkingv1.Ingress, error) {
	if desired.Namespace == "" || desired.Name == "" {
		return networkingv1.Ingress{}, errors.New("ingress namespace and name are required")
	}
	client, err := s.clients.Client(ctx, clusterID)
	if err != nil {
		return networkingv1.Ingress{}, apperror.Internal("connect cluster failed")
	}
	ingresses := client.NetworkingV1().Ingresses(desired.Namespace)
	_, err = ingresses.Get(ctx, desired.Name, metav1.GetOptions{})
	if apierrors.IsNotFound(err) {
		created, createErr := ingresses.Create(ctx, desired.DeepCopy(), metav1.CreateOptions{})
		if createErr != nil {
			return networkingv1.Ingress{}, mapAPIError(createErr)
		}
		return *created, nil
	}
	if err != nil {
		return networkingv1.Ingress{}, mapAPIError(err)
	}

	var updated *networkingv1.Ingress
	err = retry.RetryOnConflict(retry.DefaultBackoff, func() error {
		latest, getErr := ingresses.Get(ctx, desired.Name, metav1.GetOptions{})
		if getErr != nil {
			return getErr
		}
		copy := desired.DeepCopy()
		copy.ResourceVersion = latest.ResourceVersion
		copy.UID = latest.UID
		updated, getErr = ingresses.Update(ctx, copy, metav1.UpdateOptions{})
		return getErr
	})
	if err != nil {
		return networkingv1.Ingress{}, mapAPIError(err)
	}
	return *updated, nil
}
