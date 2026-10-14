package wf

import (
	"context"

	"go.uber.org/cadence/workflow"
)

func MyWorkflow(ctx workflow.Context) error {
	// The SideEffect literal is the marker PAYLOAD, not a decision sequence, so
	// it stays exempt from closure descent (cadenceids.BuildExemptSet). The
	// ExecuteActivity below is a probe, not realistic workflow code: if the
	// exemption ever regressed, descending would surface it as an ungated
	// addition and this case would stop reporting zero findings.
	workflow.SideEffect(ctx, func(ctx workflow.Context) interface{} {
		workflow.ExecuteActivity(ctx, ActA)
		return 2
	})
	return nil
}

func ActA(ctx context.Context) error { return nil }
