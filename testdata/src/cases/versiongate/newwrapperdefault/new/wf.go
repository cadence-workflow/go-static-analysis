package wf

import (
	"context"

	"go.uber.org/cadence/workflow"
)

// ActA now sits in the DEFAULT arm of a gate nested under a brand-new `if cond`
// wrapper. An in-flight execution with cond == false no longer schedules ActA, so
// the new ungated wrapper is a real hazard and must be reported — the gate's
// default arm does not make the wrapper safe.
func MyWorkflow(ctx workflow.Context) error {
	v := workflow.GetVersion(ctx, "wrap", workflow.DefaultVersion, 1)
	if cond() {
		if v == workflow.DefaultVersion {
			workflow.ExecuteActivity(ctx, ActA)
		} else {
			workflow.ExecuteActivity(ctx, ActC)
		}
	}
	return nil
}

func cond() bool { return true }

func ActA(ctx context.Context) error { return nil }
func ActC(ctx context.Context) error { return nil }
