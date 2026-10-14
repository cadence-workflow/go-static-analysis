package wf

import (
	"context"

	"go.uber.org/cadence/workflow"
)

func MyWorkflow(ctx workflow.Context) error {
	// Non-decision local computation added -> no findings (carve-out §5.4).
	msg := "starting"
	_ = msg
	workflow.ExecuteActivity(ctx, ActA)
	return nil
}

func ActA(ctx context.Context) error { return nil }
