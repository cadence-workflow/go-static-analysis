package wf

import (
	"context"
	"time"

	"go.uber.org/cadence/workflow"
)

// MyWorkflow emits exactly the same decisions in both revisions of this pair.
// The NEW revision differs only by a decision-free `if`, which Cadence replay
// cannot observe (history records decisions, not control flow), so the correct
// verdict is zero findings.
//
// The two guarded blocks below are deliberate: with more than one control-flow
// node at the same level, inserting a third one ahead of them shifts which of
// them the differ pairs with which. Every `if` shares the alignment key "IF",
// so before skeleton pruning the differ matched the activity's guard against
// the newly added empty guard and reported the activity as removed, plus an
// unrelated new wrapper. Both were phantoms.
func MyWorkflow(ctx workflow.Context, keys []string) error {
	if len(keys) > 0 {
		workflow.ExecuteActivity(ctx, ActA)
	}
	if len(keys) > 1 {
		_ = workflow.Sleep(ctx, 50*time.Millisecond)
	}
	return nil
}

func ActA(ctx context.Context) error { return nil }
