package pipeline

import (
	"fmt"
	"sort"
	"strings"
)

const (
	StepPending = "pending"
	StepRunning = "running"
	StepSuccess = "success"
	StepFailed  = "failed"
)

type Step struct {
	ID              string   `json:"id"`
	Name            string   `json:"name"`
	Action          string   `json:"action"`
	Needs           []string `json:"needs"`
	ContinueOnError bool     `json:"continue_on_error"`
}

type DAG struct {
	steps map[string]Step
	order []string
}

// Build validates step identities and dependencies, then creates a deterministic topological order.
func Build(input []Step) (*DAG, error) {
	steps := make(map[string]Step, len(input))
	indegree := make(map[string]int, len(input))
	children := make(map[string][]string, len(input))
	for _, raw := range input {
		step := raw
		step.ID = strings.TrimSpace(step.ID)
		step.Action = strings.TrimSpace(step.Action)
		if step.ID == "" || step.Action == "" {
			return nil, fmt.Errorf("step id and action are required")
		}
		if _, exists := steps[step.ID]; exists {
			return nil, fmt.Errorf("duplicate step id %q", step.ID)
		}
		step.Needs = uniqueStrings(step.Needs)
		steps[step.ID] = step
		indegree[step.ID] = 0
	}

	for id, step := range steps {
		for _, dependency := range step.Needs {
			if dependency == id {
				return nil, fmt.Errorf("step %q depends on itself", id)
			}
			if _, exists := steps[dependency]; !exists {
				return nil, fmt.Errorf("step %q needs unknown step %q", id, dependency)
			}
			indegree[id]++
			children[dependency] = append(children[dependency], id)
		}
	}

	ready := make([]string, 0, len(steps))
	for id, degree := range indegree {
		if degree == 0 {
			ready = append(ready, id)
		}
	}
	sort.Strings(ready)
	order := make([]string, 0, len(steps))
	for len(ready) > 0 {
		id := ready[0]
		ready = ready[1:]
		order = append(order, id)
		for _, child := range children[id] {
			indegree[child]--
			if indegree[child] == 0 {
				ready = append(ready, child)
				sort.Strings(ready)
			}
		}
	}
	if len(order) != len(steps) {
		return nil, fmt.Errorf("pipeline contains a dependency cycle")
	}
	return &DAG{steps: steps, order: order}, nil
}

// Order returns a copy so callers cannot mutate the DAG's deterministic order.
func (d *DAG) Order() []string {
	return append([]string(nil), d.order...)
}

// Ready returns pending steps whose dependencies have all succeeded.
// Persisting a returned step still requires a unique key or CAS in the scheduler.
func (d *DAG) Ready(status map[string]string) []Step {
	ready := make([]Step, 0)
	for _, id := range d.order {
		step := d.steps[id]
		if current := status[id]; current != "" && current != StepPending {
			continue
		}
		dependenciesReady := true
		for _, dependency := range step.Needs {
			if status[dependency] != StepSuccess {
				dependenciesReady = false
				break
			}
		}
		if dependenciesReady {
			ready = append(ready, step)
		}
	}
	return ready
}

func uniqueStrings(values []string) []string {
	seen := make(map[string]struct{}, len(values))
	result := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		if _, exists := seen[value]; exists {
			continue
		}
		seen[value] = struct{}{}
		result = append(result, value)
	}
	return result
}
