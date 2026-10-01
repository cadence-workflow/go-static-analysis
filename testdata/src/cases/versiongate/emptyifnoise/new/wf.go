package wf

import (
	"context"
	"time"

	"go.uber.org/cadence/workflow"
)

// See the OLD revision for what this pair is testing. The only change here is
// the decision-free guard at the top of the function: no decision is added,
// removed, reordered or retyped, so this pair must produce zero findings.
func MyWorkflow(ctx workflow.Context, keys []string) error {
	// Decision-free guard -- emits nothing to Cadence history.
	if len(keys) == 0 {
		keys = nil
	}
	if len(keys) > 0 {
		workflow.ExecuteActivity(ctx, ActA)
	}
	if len(keys) > 1 {
		_ = workflow.Sleep(ctx, 50*time.Millisecond)
	}
	return nil
}

func ActA(ctx context.Context) error { return nil }
