// Package maprange: ranging over a map is a warning; ranging over a slice is fine.
package maprange

import "go.uber.org/cadence/workflow"

func MyWorkflow(ctx workflow.Context) error {
	m := map[string]int{"a": 1}
	for k := range m { // map range -> warning
		_ = k
	}
	s := []int{1, 2}
	for _, v := range s { // slice range -> no finding
		_ = v
	}
	return nil
}
