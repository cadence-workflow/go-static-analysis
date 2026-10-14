// Package registered exercises registration-based seeding via
// worker.RegisterWorkflow / RegisterWorkflowWithOptions and the deprecated
// package-level workflow.Register.
package registered

import (
	"go.uber.org/cadence/worker"
	"go.uber.org/cadence/workflow"
)

// RegWF is registered with a worker rather than (only) discovered by signature.
func RegWF(ctx workflow.Context) error { return nil }

// DeprecatedWF is registered via the deprecated package-level function.
func DeprecatedWF(ctx workflow.Context) error { return nil }

func setup(w worker.Worker) {
	w.RegisterWorkflow(RegWF)
	w.RegisterWorkflowWithOptions(RegWF, workflow.RegisterOptions{Name: "reg"})
	workflow.Register(DeprecatedWF)
}
