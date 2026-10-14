package wf

import (
	"context"

	"go.uber.org/cadence/workflow"
)

func MyWorkflow(ctx workflow.Context, cond bool) error {
	workflow.ExecuteActivity(ctx, ActA)
	if cond {
		// old behavior: nothing
	}
	return nil
}

func ActA(ctx context.Context) error { return nil }
