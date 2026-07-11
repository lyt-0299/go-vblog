package release

import (
	"context"
	"encoding/json"
	"fmt"
	"vblog-stage1-book-api/internal/job"
	"vblog-stage1-book-api/internal/kube"
)

type Executor struct {
	kube *kube.Service
	repo Repository
}

func NewExecutor(kubeService *kube.Service, repo Repository) *Executor {
	return &Executor{kube: kubeService, repo: repo}
}
func (e *Executor) Execute(ctx context.Context, raw json.RawMessage, logs job.LogWriter) (json.RawMessage, error) {
	var p struct {
		ReleaseID  uint   `json:"release_id"`
		ClusterID  uint   `json:"cluster_id"`
		Namespace  string `json:"namespace"`
		Deployment string `json:"deployment"`
		Container  string `json:"container"`
		Image      string `json:"image"`
	}
	if err := json.Unmarshal(raw, &p); err != nil {
		return nil, err
	}
	_ = logs.Write(ctx, "info", "update Deployment image")
	item, err := e.kube.UpdateDeploymentImage(ctx, p.ClusterID, p.Namespace, p.Deployment, p.Container, p.Image)
	if err != nil {
		_ = e.repo.Complete(context.WithoutCancel(ctx), p.ReleaseID, StatusFailed, err.Error())
		return nil, err
	}
	record := DeploymentRecord{ReleaseID: p.ReleaseID, ClusterID: p.ClusterID, Namespace: p.Namespace, Deployment: p.Deployment, Container: p.Container, NewImage: p.Image, ResourceVersion: item.ResourceVersion}
	if err := e.repo.SaveDeployment(ctx, record); err != nil {
		return nil, fmt.Errorf("save deployment record: %w", err)
	}
	if err := e.repo.Complete(ctx, p.ReleaseID, StatusSuccess, ""); err != nil {
		return nil, err
	}
	return json.Marshal(map[string]any{"resource_version": item.ResourceVersion})
}
