package wf

import (
	"context"

	"go.uber.org/cadence/workflow"
)

// ActB moved into the VERSIONED arm of a new gate. An in-flight execution receives
// DefaultVersion, takes the empty default arm, and no longer schedules ActB, which
// breaks replay against its recorded history -> this must stay an error. The new
// gate's versioned arm must NOT act as a removal escape hatch for ActB.
func MyWorkflow(ctx workflow.Context) error {
	workflow.ExecuteActivity(ctx, ActA)
	v := workflow.GetVersion(ctx, "move-b", workflow.DefaultVersion, 1)
	if v >= 1 {
		workflow.ExecuteActivity(ctx, ActB)
	}
	return nil
}

func ActA(ctx context.Context) error { return nil }
func ActB(ctx context.Context) error { return nil }
