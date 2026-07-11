package pipeline

import (
	"reflect"
	"testing"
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
