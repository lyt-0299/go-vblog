package pipeline

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
)

const (
	StepPending = "pending"
	StepRunning = "running"
	StepSuccess = "success"
	StepFailed  = "failed"
	StepSkipped = "skipped"
)

// CycleError keeps the concrete loop so a pipeline author can fix the YAML
// without guessing which dependency in a large graph is wrong.
type CycleError struct{ Path []string }

func (e *CycleError) Error() string {
	return "pipeline dependency cycle: " + strings.Join(e.Path, " -> ")
}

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
		return nil, &CycleError{Path: findCycle(steps)}
	}
	return &DAG{steps: steps, order: order}, nil
}

// Run executes ready steps in deterministic waves. The callback is the adapter
// boundary to a real Job/Release executor; this package owns dependency and
// failure propagation, while the callback owns the side effect itself.
func (d *DAG) Run(ctx context.Context, maxParallel int, execute func(context.Context, Step) error) (map[string]string, error) {
	if d == nil || execute == nil {
		return nil, errors.New("dag and execute callback are required")
	}
	if maxParallel < 1 {
		return nil, errors.New("maxParallel must be positive")
	}

	status := make(map[string]string, len(d.steps))
	for id := range d.steps {
		status[id] = StepPending
	}
	var failures []error
	for {
		if err := ctx.Err(); err != nil {
			return status, err
		}
		d.markBlocked(status)
		ready := d.Ready(status)
		if len(ready) == 0 {
			break
		}

		semaphore := make(chan struct{}, maxParallel)
		var wg sync.WaitGroup
		var mu sync.Mutex
		for _, step := range ready {
			status[step.ID] = StepRunning
			wg.Add(1)
			go func(step Step) {
				defer wg.Done()
				select {
				case semaphore <- struct{}{}:
					defer func() { <-semaphore }()
				case <-ctx.Done():
					mu.Lock()
					status[step.ID] = StepPending
					mu.Unlock()
					return
				}
				err := execute(ctx, step)
				mu.Lock()
				defer mu.Unlock()
				if err != nil {
					status[step.ID] = StepFailed
					failures = append(failures, fmt.Errorf("step %s: %w", step.ID, err))
					return
				}
				status[step.ID] = StepSuccess
			}(step)
		}
		wg.Wait()
	}
	return status, errors.Join(failures...)
}

func (d *DAG) markBlocked(status map[string]string) {
	changed := true
	for changed {
		changed = false
		for _, id := range d.order {
			if status[id] != StepPending {
				continue
			}
			for _, dependencyID := range d.steps[id].Needs {
				dependency := d.steps[dependencyID]
				dependencyStatus := status[dependencyID]
				if dependencyStatus == StepFailed && !dependency.ContinueOnError || dependencyStatus == StepSkipped {
					status[id] = StepSkipped
					changed = true
					break
				}
			}
		}
	}
}

func findCycle(steps map[string]Step) []string {
	const (
		unseen = iota
		visiting
		done
	)
	state := make(map[string]int, len(steps))
	stack := make([]string, 0, len(steps))
	position := make(map[string]int, len(steps))
	ids := make([]string, 0, len(steps))
	for id := range steps {
		ids = append(ids, id)
	}
	sort.Strings(ids)

	var visit func(string) []string
	visit = func(id string) []string {
		state[id] = visiting
		position[id] = len(stack)
		stack = append(stack, id)
		dependencies := append([]string(nil), steps[id].Needs...)
		sort.Strings(dependencies)
		for _, dependency := range dependencies {
			switch state[dependency] {
			case unseen:
				if cycle := visit(dependency); len(cycle) > 0 {
					return cycle
				}
			case visiting:
				start := position[dependency]
				cycle := append([]string(nil), stack[start:]...)
				return append(cycle, dependency)
			}
		}
		stack = stack[:len(stack)-1]
		delete(position, id)
		state[id] = done
		return nil
	}
	for _, id := range ids {
		if state[id] == unseen {
			if cycle := visit(id); len(cycle) > 0 {
				return cycle
			}
		}
	}
	return nil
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
			dependencyStatus := status[dependency]
			dependencyStep := d.steps[dependency]
			if dependencyStatus != StepSuccess && !(dependencyStatus == StepFailed && dependencyStep.ContinueOnError) {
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
