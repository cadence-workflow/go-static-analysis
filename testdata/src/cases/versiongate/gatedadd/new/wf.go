package wf

import (
	"context"

	"go.uber.org/cadence/workflow"
)

func MyWorkflow(ctx workflow.Context) error {
	workflow.ExecuteActivity(ctx, ActA)
	// New activity added behind a NEW version gate -> safe (PASS).
	v := workflow.GetVersion(ctx, "add-b", workflow.DefaultVersion, 1)
	if v == workflow.DefaultVersion {
		// old behavior: nothing
	} else {
		workflow.ExecuteActivity(ctx, ActB)
	}
	return nil
}

func ActA(ctx context.Context) error { return nil }
func ActB(ctx context.Context) error { return nil }
