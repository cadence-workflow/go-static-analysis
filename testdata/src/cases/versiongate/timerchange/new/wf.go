package wf

import (
	"time"

	"go.uber.org/cadence/workflow"
)

func MyWorkflow(ctx workflow.Context) error {
	workflow.Sleep(ctx, 10*time.Second) // duration changed -> violation
	return nil
}
