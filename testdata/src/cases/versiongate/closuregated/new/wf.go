package wf

import (
	"context"

	"go.uber.org/cadence/workflow"
)

func MyWorkflow(ctx workflow.Context) error {
	handle := func() {
		workflow.ExecuteActivity(ctx, ActA)
		// Same addition as closureadd, but behind a NEW gate bound and tested
		// inside the closure. In-flight runs replay at DefaultVersion and never
		// reach it. Safe (PASS).
		v := workflow.GetVersion(ctx, "add-b", workflow.DefaultVersion, 1)
		if v >= 1 {
			workflow.ExecuteActivity(ctx, ActB)
		}
	}
	handle()
	return nil
}

func ActA(ctx context.Context) error { return nil }
func ActB(ctx context.Context) error { return nil }
