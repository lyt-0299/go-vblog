package pipeline

import (
	"fmt"
	"sort"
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

func Build(steps []Step) (*DAG, error) {
	items := make(map[string]Step, len(steps))
	indegree := make(map[string]int, len(steps))
	children := make(map[string][]string, len(steps))
	for _, step := range steps {
		if step.ID == "" || step.Action == "" {
			return nil, fmt.Errorf("step id and action are required")
		}
		if _, exists := items[step.ID]; exists {
			return nil, fmt.Errorf("duplicate step id %s", step.ID)
		}
		items[step.ID] = step
		indegree[step.ID] = 0
	}
	for _, step := range steps {
		seenNeeds := map[string]struct{}{}
		for _, dependency := range step.Needs {
			if dependency == step.ID {
				return nil, fmt.Errorf("step %s depends on itself", step.ID)
			}
			if _, exists := items[dependency]; !exists {
				return nil, fmt.Errorf("step %s needs unknown step %s", step.ID, dependency)
			}
			if _, duplicate := seenNeeds[dependency]; duplicate {
				continue
			}
			seenNeeds[dependency] = struct{}{}
			indegree[step.ID]++
			children[dependency] = append(children[dependency], step.ID)
		}
	}
	ready := make([]string, 0)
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
	return &DAG{steps: items, order: order}, nil
}

func (d *DAG) Order() []string { return append([]string(nil), d.order...) }

// Ready 只返回所有依赖已经成功、并且自身仍处于 Pending 的步骤。
// 调度器仍需使用数据库唯一键/CAS 防止多个实例重复创建执行。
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
