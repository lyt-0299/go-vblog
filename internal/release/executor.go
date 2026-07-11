package release

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	"vblog-stage1-book-api/internal/job"
)

type DeploymentOperator interface {
	GetDeploymentImage(context.Context, uint, string, string, string) (string, error)
	UpdateDeploymentImage(context.Context, uint, string, string, string, string) (appsv1.Deployment, error)
	WaitDeploymentRollout(context.Context, uint, string, string) error
}

type Executor struct {
	kube DeploymentOperator
	repo Repository
}

func NewExecutor(kubeService DeploymentOperator, repo Repository) *Executor {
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
	oldImage, err := e.kube.GetDeploymentImage(ctx, p.ClusterID, p.Namespace, p.Deployment, p.Container)
	if err != nil {
		_ = e.repo.Complete(context.WithoutCancel(ctx), p.ReleaseID, StatusFailed, err.Error())
		return nil, err
	}
	record := DeploymentRecord{ReleaseID: p.ReleaseID, ClusterID: p.ClusterID, Namespace: p.Namespace, Deployment: p.Deployment, Container: p.Container, OldImage: oldImage, NewImage: p.Image}
	// 修改 Kubernetes 前先保存回滚目标；Create 会回填 record.ID，供成功后更新 resourceVersion。
	if err := e.repo.SaveDeployment(ctx, &record); err != nil {
		return nil, fmt.Errorf("save deployment record: %w", err)
	}
	_ = logs.Write(ctx, "info", "update Deployment image")
	item, err := e.kube.UpdateDeploymentImage(ctx, p.ClusterID, p.Namespace, p.Deployment, p.Container, p.Image)
	if err != nil {
		_ = e.repo.Complete(context.WithoutCancel(ctx), p.ReleaseID, StatusFailed, err.Error())
		return nil, err
	}
	if err := e.repo.SetDeploymentResourceVersion(ctx, record.ID, item.ResourceVersion); err != nil {
		return nil, fmt.Errorf("save deployment resource version: %w", err)
	}
	if err := e.kube.WaitDeploymentRollout(ctx, p.ClusterID, p.Namespace, p.Deployment); err != nil {
		_ = logs.Write(context.WithoutCancel(ctx), "warn", "rollout failed, restore previous image")
		_ = e.repo.Complete(context.WithoutCancel(ctx), p.ReleaseID, StatusRollingBack, err.Error())
		rollbackCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Minute)
		defer cancel()
		if _, rollbackErr := e.kube.UpdateDeploymentImage(rollbackCtx, p.ClusterID, p.Namespace, p.Deployment, p.Container, oldImage); rollbackErr != nil {
			failure := fmt.Errorf("rollout failed: %v; rollback update failed: %w", err, rollbackErr)
			_ = e.repo.Complete(context.WithoutCancel(ctx), p.ReleaseID, StatusFailed, failure.Error())
			return nil, failure
		}
		if rollbackErr := e.kube.WaitDeploymentRollout(rollbackCtx, p.ClusterID, p.Namespace, p.Deployment); rollbackErr != nil {
			failure := fmt.Errorf("rollout failed: %v; rollback rollout failed: %w", err, rollbackErr)
			_ = e.repo.Complete(context.WithoutCancel(ctx), p.ReleaseID, StatusFailed, failure.Error())
			return nil, failure
		}
		_ = e.repo.Complete(context.WithoutCancel(ctx), p.ReleaseID, StatusRolledBack, err.Error())
		return nil, fmt.Errorf("rollout failed and previous image was restored: %w", err)
	}
	if err := e.repo.Complete(ctx, p.ReleaseID, StatusSuccess, ""); err != nil {
		return nil, err
	}
	return json.Marshal(map[string]any{"resource_version": item.ResourceVersion})
}
