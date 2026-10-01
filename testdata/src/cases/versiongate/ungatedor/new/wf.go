package wf

import (
	"context"

	"go.uber.org/cadence/workflow"
)

func MyWorkflow(ctx workflow.Context, flag bool) error {
	workflow.ExecuteActivity(ctx, ActA)
	// Negative control: with `||` an in-flight execution reaches ActB whenever flag
	// is true, even replaying at DefaultVersion. This gates nothing -> ERROR.
	v := workflow.GetVersion(ctx, "add-b", workflow.DefaultVersion, 1)
	if v >= 1 || flag {
		workflow.ExecuteActivity(ctx, ActB)
	}
	return nil
}

func ActA(ctx context.Context) error { return nil }
func ActB(ctx context.Context) error { return nil }
