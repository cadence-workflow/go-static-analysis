// Package basicwf: a workflow function that calls a plain helper.
//
// pureHelper does NOT take a workflow context; it is in the domain ONLY because
// it is transitively reachable from a workflow. This is the important case —
// non-determinism frequently hides in ordinary helpers. notCalled is unreachable
// from any workflow and must stay out of the domain.
package basicwf

import "go.uber.org/cadence/workflow"

// MyWorkflow is a workflow entry point (first param is workflow.Context).
func MyWorkflow(ctx workflow.Context) error {
	_ = workflow.Now(ctx)
	pureHelper()
	return nil
}

// pureHelper has no workflow context but is reachable from a workflow.
func pureHelper() {}

// notCalled is never reached from a workflow.
func notCalled() int { return 42 }
