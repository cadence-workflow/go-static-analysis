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
}

func ActA(ctx context.Context) error { return nil }
