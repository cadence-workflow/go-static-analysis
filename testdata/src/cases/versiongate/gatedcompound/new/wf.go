package wf

import (
	"context"

	"go.uber.org/cadence/workflow"
)

func MyWorkflow(ctx workflow.Context, flag bool) error {
	workflow.ExecuteActivity(ctx, ActA)
	// The version comparison is one conjunct of the guard. In-flight executions
	// replay with v == DefaultVersion and can never reach ActB, so this is a real
	// gate. Safe (PASS).
	v := workflow.GetVersion(ctx, "add-b", workflow.DefaultVersion, 1)
	if v >= 1 && flag {
		workflow.ExecuteActivity(ctx, ActB)
	}
	return nil
}

func ActA(ctx context.Context) error { return nil }
func ActB(ctx context.Context) error { return nil }
