package wf

import (
	"context"

	"go.uber.org/cadence/workflow"
)

func MyWorkflow(ctx workflow.Context, flag bool) error {
	workflow.ExecuteActivity(ctx, ActA)
	return nil
}

func ActA(ctx context.Context) error { return nil }
