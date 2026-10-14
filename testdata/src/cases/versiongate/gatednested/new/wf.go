package wf

import (
	"context"

	"go.uber.org/cadence/workflow"
)

func MyWorkflow(ctx workflow.Context, cond bool) error {
	workflow.ExecuteActivity(ctx, ActA)
	// New activity added behind a NEW version gate that sits inside an unrelated
	// enclosing if — the gate variable is bound one block up. Safe (PASS).
	v := workflow.GetVersion(ctx, "add-b", workflow.DefaultVersion, 1)
	if cond {
		if v >= 1 {
			workflow.ExecuteActivity(ctx, ActB)
		}
	}
	return nil
}

func ActA(ctx context.Context) error { return nil }
func ActB(ctx context.Context) error { return nil }
