package wf

import (
	"context"

	"go.uber.org/cadence/workflow"
)

func MyWorkflow(ctx workflow.Context) error {
	// Only the activity's INPUT ARGUMENT value changed (1 -> 2). The scheduled
	// activity identity/order is unchanged -> no findings (carve-out §5.2).
	workflow.ExecuteActivity(ctx, ActA, 2)
	return nil
}

func ActA(ctx context.Context, n int) error { return nil }
