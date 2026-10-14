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
	workflow.ExecuteActivity(ctx, ActB) // added inside a helper -> spec-008 misses this; we flag it
}

func ActA(ctx context.Context) error { return nil }
func ActB(ctx context.Context) error { return nil }
