package wf

import (
	"context"

	"go.uber.org/cadence/workflow"
)

func MyWorkflow(ctx workflow.Context) error {
	workflow.ExecuteActivity(ctx, ActA) // ActB removed -> violation
	return nil
}

func ActA(ctx context.Context) error { return nil }
