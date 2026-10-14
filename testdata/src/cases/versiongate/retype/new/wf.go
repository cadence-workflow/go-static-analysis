package wf

import (
	"context"

	"go.uber.org/cadence/workflow"
)

func MyWorkflow(ctx workflow.Context) error {
	workflow.ExecuteActivity(ctx, ActB) // same slot now schedules a different activity -> violation
	return nil
}

func ActB(ctx context.Context) error { return nil }
