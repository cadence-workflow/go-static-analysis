package wf

import (
	"context"

	"go.uber.org/cadence/workflow"
)

func MyWorkflow(ctx workflow.Context) error {
	// The GetVersion("chg") gate was removed while old workflows may still replay it -> violation.
	workflow.ExecuteActivity(ctx, ActA)
	return nil
}

func ActA(ctx context.Context) error { return nil }
