package pipeline

import (
	"fmt"
	"testing"
)

func BenchmarkBuildLinearDAG(b *testing.B) {
	steps := make([]Step, 500)
	for i := range steps {
		steps[i] = Step{ID: fmt.Sprintf("step-%03d", i), Action: "run"}
		if i > 0 {
			steps[i].Needs = []string{steps[i-1].ID}
		}
	}

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := Build(steps); err != nil {
			b.Fatal(err)
		}
	}
}
