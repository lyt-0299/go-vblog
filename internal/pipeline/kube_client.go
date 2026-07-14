package pipeline

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

type ContainerImage struct {
	Name  string `json:"name"`
	Image string `json:"image"`
}

type DeploymentSummary struct {
	Namespace         string           `json:"namespace"`
	Name              string           `json:"name"`
	UID               string           `json:"uid"`
	DesiredReplicas   int32            `json:"desired_replicas"`
	ReadyReplicas     int32            `json:"ready_replicas"`
	UpdatedReplicas   int32            `json:"updated_replicas"`
	AvailableReplicas int32            `json:"available_replicas"`
	Containers        []ContainerImage `json:"containers"`
	Generation        int64            `json:"generation"`
	ResourceVersion   string           `json:"resource_version"`
}

type DeploymentPage struct {
	Items           []DeploymentSummary `json:"items"`
	Continue        string              `json:"continue"`
	ResourceVersion string              `json:"resource_version"`
}

type ListDeploymentsQuery struct {
	Namespace     string
	LabelSelector string
	Limit         int64
	Continue      string
}

type UpdateDeploymentImageInput struct {
	Namespace string `json:"-"`
	Name      string `json:"-"`
	Container string `json:"container" binding:"required,max=63"`
	Image     string `json:"image" binding:"required,max=512"`
}

type DeploymentImageResult struct {
	Namespace       string `json:"namespace"`
	Name            string `json:"name"`
	UID             string `json:"uid"`
	Container       string `json:"container"`
	PreviousImage   string `json:"previous_image"`
	Image           string `json:"image"`
	Changed         bool   `json:"changed"`
	Generation      int64  `json:"generation"`
	ResourceVersion string `json:"resource_version"`
}

type KubeClient interface {
	ListDeployments(context.Context, Identity, ListDeploymentsQuery) (DeploymentPage, error)
	UpdateDeploymentImage(context.Context, Identity, UpdateDeploymentImageInput) (DeploymentImageResult, error)
}

var _ KubeClient = (*Client)(nil)

func (c *Client) ListDeployments(
	ctx context.Context,
	identity Identity,
	query ListDeploymentsQuery,
) (DeploymentPage, error) {
	endpoint, err := c.kubeDeploymentsURL(query.Namespace)
	if err != nil {
		return DeploymentPage{}, err
	}
	values := endpoint.Query()
	if selector := strings.TrimSpace(query.LabelSelector); selector != "" {
		values.Set("label_selector", selector)
	}
	if query.Limit > 0 {
		values.Set("limit", strconv.FormatInt(query.Limit, 10))
	}
	if query.Continue != "" {
		values.Set("continue", query.Continue)
	}
	endpoint.RawQuery = values.Encode()

	var output DeploymentPage
	if err := c.do(ctx, identity, http.MethodGet, endpoint, nil, &output); err != nil {
		return DeploymentPage{}, err
	}
	if output.Items == nil {
		output.Items = []DeploymentSummary{}
	}
	for i := range output.Items {
		if output.Items[i].Containers == nil {
			output.Items[i].Containers = []ContainerImage{}
		}
	}
	return output, nil
}

func (c *Client) UpdateDeploymentImage(
	ctx context.Context,
	identity Identity,
	input UpdateDeploymentImageInput,
) (DeploymentImageResult, error) {
	endpoint, err := c.kubeDeploymentImageURL(input.Namespace, input.Name)
	if err != nil {
		return DeploymentImageResult{}, err
	}
	payload, err := json.Marshal(input)
	if err != nil {
		return DeploymentImageResult{}, fmt.Errorf("encode deployment image update: %w", err)
	}
	var output DeploymentImageResult
	if err := c.do(ctx, identity, http.MethodPatch, endpoint, bytes.NewReader(payload), &output); err != nil {
		return DeploymentImageResult{}, err
	}
	return output, nil
}

func (c *Client) kubeDeploymentsURL(namespace string) (*url.URL, error) {
	namespace, err := safeKubePathSegment(namespace, "namespace")
	if err != nil {
		return nil, err
	}
	return c.baseURL.JoinPath("api", "v1", "kube", "namespaces", namespace, "deployments"), nil
}

func (c *Client) kubeDeploymentImageURL(namespace, name string) (*url.URL, error) {
	endpoint, err := c.kubeDeploymentsURL(namespace)
	if err != nil {
		return nil, err
	}
	name, err = safeKubePathSegment(name, "deployment name")
	if err != nil {
		return nil, err
	}
	return endpoint.JoinPath(name, "image"), nil
}

func safeKubePathSegment(value, field string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" || len(value) > 253 || value == "." || value == ".." || strings.ContainsAny(value, "/?#") {
		return "", fmt.Errorf("invalid %s", field)
	}
	return value, nil
}
