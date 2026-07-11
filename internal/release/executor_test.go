package release

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	appsv1 "k8s.io/api/apps/v1"
)

type fakeDeploymentOperator struct {
	images    []string
	waitCalls int
	failFirst bool
}

func (f *fakeDeploymentOperator) GetDeploymentImage(context.Context, uint, string, string, string) (string, error) {
	return "registry/vblog:old", nil
}
func (f *fakeDeploymentOperator) UpdateDeploymentImage(_ context.Context, _ uint, _, _, _, image string) (appsv1.Deployment, error) {
	f.images = append(f.images, image)
	return appsv1.Deployment{}, nil
}
func (f *fakeDeploymentOperator) WaitDeploymentRollout(context.Context, uint, string, string) error {
	f.waitCalls++
	if f.failFirst && f.waitCalls == 1 {
		return errors.New("progress deadline exceeded")
	}
	return nil
}

type fakeReleaseRepo struct{ statuses []string }

func (f *fakeReleaseRepo) Create(context.Context, *Release) error                   { return nil }
func (f *fakeReleaseRepo) Get(context.Context, uint) (Release, error)               { return Release{}, nil }
func (f *fakeReleaseRepo) Approve(context.Context, Release, Approval, string) error { return nil }
func (f *fakeReleaseRepo) BindJob(context.Context, uint, string, uint) error        { return nil }
func (f *fakeReleaseRepo) SaveDeployment(_ context.Context, item *DeploymentRecord) error {
	item.ID = 11
	return nil
}
func (f *fakeReleaseRepo) SetDeploymentResourceVersion(context.Context, uint, string) error {
	return nil
}
func (f *fakeReleaseRepo) Complete(_ context.Context, _ uint, status, _ string) error {
	f.statuses = append(f.statuses, status)
	return nil
}

type discardReleaseLog struct{}

func (discardReleaseLog) Write(context.Context, string, string) error { return nil }

func TestExecutorRestoresOldImageWhenRolloutFails(t *testing.T) {
	operator := &fakeDeploymentOperator{failFirst: true}
	repo := &fakeReleaseRepo{}
	params, _ := json.Marshal(map[string]any{
		"release_id": 7, "cluster_id": 1, "namespace": "prod", "deployment": "vblog", "container": "app", "image": "registry/vblog:new",
	})
	_, err := NewExecutor(operator, repo).Execute(context.Background(), params, discardReleaseLog{})
	if err == nil {
		t.Fatal("expected rollout failure after successful rollback")
	}
	if len(operator.images) != 2 || operator.images[0] != "registry/vblog:new" || operator.images[1] != "registry/vblog:old" {
		t.Fatalf("images=%v", operator.images)
	}
	if got := repo.statuses[len(repo.statuses)-1]; got != StatusRolledBack {
		t.Fatalf("statuses=%v", repo.statuses)
	}
}
