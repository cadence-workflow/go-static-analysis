// Package sideeffect exercises the SideEffect escape hatch (spec §5): a
// non-deterministic call inside the func literal passed to workflow.SideEffect
// is sanctioned (its result is recorded in history) and must be exempt, while a
// bare non-deterministic call in the same workflow must still be flagged.
package sideeffect

import (
	"time"

	"go.uber.org/cadence/workflow"
)

// MyWorkflow has one exempt time.Now (inside SideEffect) and one bare time.Now.
func MyWorkflow(ctx workflow.Context) error {
	// Exempt: recorded via SideEffect.
	_ = workflow.SideEffect(ctx, func(ctx workflow.Context) interface{} {
		return time.Now()
	})
	// Not exempt: runs directly in the workflow.
	_ = time.Now()
	return nil
}
