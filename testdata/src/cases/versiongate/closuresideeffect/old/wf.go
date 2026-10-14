package wf

import (
	"go.uber.org/cadence/workflow"
)

func MyWorkflow(ctx workflow.Context) error {
	workflow.SideEffect(ctx, func(ctx workflow.Context) interface{} {
		return 1
	})
	return nil
}
