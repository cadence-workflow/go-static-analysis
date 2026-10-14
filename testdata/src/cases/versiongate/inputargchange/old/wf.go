package wf

import (
	"context"

	"go.uber.org/cadence/workflow"
)

func MyWorkflow(ctx workflow.Context) error {
	workflow.ExecuteActivity(ctx, ActA, 1)
	return nil
}

func ActA(ctx context.Context, n int) error { return nil }
