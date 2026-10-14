package wf

import (
	"time"

	"go.uber.org/cadence/workflow"
)

func MyWorkflow(ctx workflow.Context) error {
	workflow.Sleep(ctx, 5*time.Second)
	return nil
}
