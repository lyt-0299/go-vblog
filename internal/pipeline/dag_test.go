package pipeline

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestBuildAndReadyDiamondPipeline(t *testing.T) {
	dag, err := Build([]Step{
		{ID: "deploy", Action: "deploy", Needs: []string{"test", "scan"}},
		{ID: "build", Action: "build"},
		{ID: "scan", Action: "scan", Needs: []string{"build"}},
		{ID: "test", Action: "test", Needs: []string{"build"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := dag.Order(), []string{"build", "scan", "test", "deploy"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("order=%v want=%v", got, want)
	}
	if got := stepIDs(dag.Ready(nil)); !reflect.DeepEqual(got, []string{"build"}) {
		t.Fatalf("initial ready=%v", got)
	}
	status := map[string]string{"build": StepSuccess, "scan": StepPending, "test": StepPending}
	if got := stepIDs(dag.Ready(status)); !reflect.DeepEqual(got, []string{"scan", "test"}) {
		t.Fatalf("parallel ready=%v", got)
	}
}

func TestBuildRejectsInvalidDependencies(t *testing.T) {
	tests := []struct {
		name  string
		steps []Step
	}{
		{name: "duplicate id", steps: []Step{{ID: "build", Action: "one"}, {ID: "build", Action: "two"}}},
		{name: "unknown dependency", steps: []Step{{ID: "deploy", Action: "deploy", Needs: []string{"build"}}}},
		{name: "self dependency", steps: []Step{{ID: "build", Action: "build", Needs: []string{"build"}}}},
		{name: "cycle", steps: []Step{{ID: "a", Action: "a", Needs: []string{"b"}}, {ID: "b", Action: "b", Needs: []string{"a"}}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := Build(tt.steps); err == nil {
				t.Fatal("expected validation error")
			}
		})
	}
}

func TestBuildReportsConcreteCycle(t *testing.T) {
	_, err := Build([]Step{
		{ID: "build", Action: "build", Needs: []string{"deploy"}},
		{ID: "test", Action: "test", Needs: []string{"build"}},
		{ID: "deploy", Action: "deploy", Needs: []string{"test"}},
	})
	var cycle *CycleError
	if !errors.As(err, &cycle) {
		t.Fatalf("err=%T %v", err, err)
	}
	if got := strings.Join(cycle.Path, " -> "); got != "build -> deploy -> test -> build" {
		t.Fatalf("cycle=%s", got)
	}
}

func TestDAGRunParallelAndPropagatesFailure(t *testing.T) {
	dag, err := Build([]Step{
		{ID: "build", Action: "build"},
		{ID: "scan", Action: "scan", Needs: []string{"build"}},
		{ID: "test", Action: "test", Needs: []string{"build"}},
		{ID: "deploy", Action: "deploy", Needs: []string{"scan", "test"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	running, maximum := 0, 0
	status, runErr := dag.Run(context.Background(), 2, func(_ context.Context, step Step) error {
		mu.Lock()
		running++
		if running > maximum {
			maximum = running
		}
		mu.Unlock()
		time.Sleep(10 * time.Millisecond)
		mu.Lock()
		running--
		mu.Unlock()
		if step.ID == "scan" {
			return errors.New("vulnerability found")
		}
		return nil
	})
	if runErr == nil || status["scan"] != StepFailed || status["deploy"] != StepSkipped {
		t.Fatalf("status=%v err=%v", status, runErr)
	}
	if maximum != 2 {
		t.Fatalf("maximum concurrency=%d", maximum)
	}
}

func TestDAGRunContinueOnErrorAllowsDependent(t *testing.T) {
	dag, err := Build([]Step{
		{ID: "notify", Action: "notify", ContinueOnError: true},
		{ID: "cleanup", Action: "cleanup", Needs: []string{"notify"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	status, runErr := dag.Run(context.Background(), 1, func(_ context.Context, step Step) error {
		if step.ID == "notify" {
			return errors.New("webhook unavailable")
		}
		return nil
	})
	if runErr == nil || status["notify"] != StepFailed || status["cleanup"] != StepSuccess {
		t.Fatalf("status=%v err=%v", status, runErr)
	}
}

func TestBuildDeduplicatesNeeds(t *testing.T) {
	dag, err := Build([]Step{{ID: "build", Action: "build"}, {ID: "deploy", Action: "deploy", Needs: []string{"build", "build"}}})
	if err != nil {
		t.Fatal(err)
	}
	if got := stepIDs(dag.Ready(map[string]string{"build": StepSuccess})); !reflect.DeepEqual(got, []string{"deploy"}) {
		t.Fatalf("ready=%v", got)
	}
}

func stepIDs(steps []Step) []string {
	ids := make([]string, 0, len(steps))
	for _, step := range steps {
		ids = append(ids, step.ID)
	}
	return ids
}
