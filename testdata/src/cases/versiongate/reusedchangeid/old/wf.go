package wf

import (
	"context"

	"go.uber.org/cadence/workflow"
)

func MyWorkflow(ctx workflow.Context) error {
	v := workflow.GetVersion(ctx, "chg", workflow.DefaultVersion, 1)
	if v != workflow.DefaultVersion {
		workflow.ExecuteActivity(ctx, ActB)
	}
	return nil
}

func ActB(ctx context.Context) error { return nil }
