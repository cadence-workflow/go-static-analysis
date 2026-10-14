// Package activityboundary: a workflow that schedules an activity via
// workflow.ExecuteActivity. The activity implementation (MyActivity) must NOT be
// pulled into the workflow domain — the boundary edge is recorded but not
// descended. The directly-called helper() must be in the domain.
package activityboundary

import (
	"context"
	"time"

	"go.uber.org/cadence/workflow"
)

func MyWorkflow(ctx workflow.Context) {
	workflow.ExecuteActivity(ctx, MyActivity)
	helper(ctx)
}

func helper(ctx workflow.Context) {}

// MyActivity is an activity implementation: it takes the standard library
// context and may legitimately be non-deterministic (time.Now). It is reachable
// only as an ExecuteActivity target, so it must stay out of the workflow domain.
func MyActivity(ctx context.Context) time.Time { return time.Now() }
