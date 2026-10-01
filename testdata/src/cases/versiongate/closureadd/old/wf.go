package wf

import (
	"context"

	"go.uber.org/cadence/workflow"
)

func MyWorkflow(ctx workflow.Context) error {
	handle := func() {
		workflow.ExecuteActivity(ctx, ActA)
	}
	handle()
	return nil
}

func ActA(ctx context.Context) error { return nil }
