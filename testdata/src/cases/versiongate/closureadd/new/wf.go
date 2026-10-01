package wf

import (
	"context"

	"go.uber.org/cadence/workflow"
)

func MyWorkflow(ctx workflow.Context) error {
	handle := func() {
		workflow.ExecuteActivity(ctx, ActA)
		workflow.ExecuteActivity(ctx, ActB) // added inside a closure, ungated -> violation
	}
	handle()
	return nil
}

func ActA(ctx context.Context) error { return nil }
func ActB(ctx context.Context) error { return nil }
