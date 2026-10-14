package wf

import (
	"context"

	"go.uber.org/cadence/workflow"
)

func MyWorkflow(ctx workflow.Context) error {
	// Reuses the pre-existing changeID "chg" to gate NEW additional behavior -> violation.
	v := workflow.GetVersion(ctx, "chg", workflow.DefaultVersion, 1)
	if v != workflow.DefaultVersion {
		workflow.ExecuteActivity(ctx, ActB)
		workflow.ExecuteActivity(ctx, ActC)
	}
	return nil
}

func ActB(ctx context.Context) error { return nil }
func ActC(ctx context.Context) error { return nil }
