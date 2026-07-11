package pipeline

import "testing"

func TestBuildRejectsCycle(t *testing.T) {
	_, err := Build([]Step{{ID: "build", Action: "build", Needs: []string{"test"}}, {ID: "test", Action: "test", Needs: []string{"build"}}})
	if err == nil {
		t.Fatal("cycle accepted")
	}
}

func TestReadyAfterParallelDependencies(t *testing.T) {
	dag, err := Build([]Step{{ID: "lint", Action: "lint"}, {ID: "test", Action: "test"}, {ID: "build", Action: "build", Needs: []string{"lint", "test"}}})
	if err != nil {
		t.Fatal(err)
	}
	initial := dag.Ready(map[string]string{})
	if len(initial) != 2 {
		t.Fatalf("initial ready=%v", initial)
	}
	after := dag.Ready(map[string]string{"lint": StepSuccess, "test": StepSuccess})
	if len(after) != 1 || after[0].ID != "build" {
		t.Fatalf("ready=%v", after)
	}
}
