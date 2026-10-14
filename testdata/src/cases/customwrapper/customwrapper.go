// Package customwrapper exercises accepts_nondet_params: a user-defined wrapper
// that runs its func-literal argument the way workflow.SideEffect does. With the
// wrapper named in the config, the literal (and its time.Now) is exempt; without
// it, the time.Now is flagged.
package customwrapper

import (
	"time"

	"go.uber.org/cadence/workflow"
)

// MyWorkflow delegates a non-deterministic read to a project-specific wrapper.
func MyWorkflow(ctx workflow.Context) error {
	_ = Wrap(ctx, func() interface{} {
		return time.Now()
	})
	return nil
}

// Wrap records the result of fn in history, like workflow.SideEffect.
func Wrap(ctx workflow.Context, fn func() interface{}) interface{} {
	return fn()
}
