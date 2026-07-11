package job

import (
	"testing"
	"time"
)

func TestKubernetesJobBuilderBuildsBoundedJob(t *testing.T) {
	builder, _ := NewKubernetesJobBuilder([]string{"registry.internal/ops/"}, 10*time.Minute)
	item, err := builder.Build(KubernetesJobRequest{
		RunID: 7, Namespace: "ops-jobs", Image: "registry.internal/ops/check:v1", Args: []string{"--target", "web"},
		ServiceAccount: "vblog-job", Timeout: time.Hour, CPULimit: "500m", MemoryLimit: "256Mi",
	})
	if err != nil {
		t.Fatal(err)
	}
	if item.Name != "vblog-run-7" || *item.Spec.ActiveDeadlineSeconds != 600 || *item.Spec.BackoffLimit != 0 {
		t.Fatalf("job=%+v", item.Spec)
	}
}

func TestKubernetesJobBuilderRejectsForeignImage(t *testing.T) {
	builder, _ := NewKubernetesJobBuilder([]string{"registry.internal/ops/"}, 10*time.Minute)
	_, err := builder.Build(KubernetesJobRequest{
		RunID: 8, Namespace: "ops-jobs", Image: "docker.io/library/busybox:latest", ServiceAccount: "vblog-job",
		CPULimit: "100m", MemoryLimit: "64Mi",
	})
	if err == nil {
		t.Fatal("expected foreign image rejection")
	}
}
