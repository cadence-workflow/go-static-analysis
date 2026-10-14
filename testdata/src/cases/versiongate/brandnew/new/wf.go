package wf

import (
	"context"

	"go.uber.org/cadence/workflow"
)

func MyWorkflow(ctx workflow.Context) error {
	workflow.ExecuteActivity(ctx, ActA)
	return nil
}

// Another is a brand-new workflow (no OLD counterpart) -> no findings (carve-out §5.1).
func Another(ctx workflow.Context) error {
	workflow.ExecuteActivity(ctx, ActB)
	return nil
}

func ActA(ctx context.Context) error { return nil }
func ActB(ctx context.Context) error { return nil }
