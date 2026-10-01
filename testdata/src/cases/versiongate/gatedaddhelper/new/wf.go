package wf

import (
	"context"

	"go.uber.org/cadence/workflow"
)

func MyWorkflow(ctx workflow.Context) error {
	stepTwo(ctx)
	return nil
}

func stepTwo(ctx workflow.Context) {
	workflow.ExecuteActivity(ctx, ActA)
	// Added behind a new gate, inside a helper -> safe (PASS) and interprocedural.
	v := workflow.GetVersion(ctx, "add-b", workflow.DefaultVersion, 1)
	if v != workflow.DefaultVersion {
		workflow.ExecuteActivity(ctx, ActB)
	}
}

func ActA(ctx context.Context) error { return nil }
func ActB(ctx context.Context) error { return nil }
