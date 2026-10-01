// Package vgtwohop exercises interprocedural skeleton inlining: the workflow
// schedules ActA directly, then calls stepTwo, which schedules ActB. The
// extracted skeleton must inline stepTwo so ActB appears in order after ActA.
package vgtwohop

import (
	"context"

	"go.uber.org/cadence/workflow"
)

func MyWorkflow(ctx workflow.Context) error {
	workflow.ExecuteActivity(ctx, ActA)
	stepTwo(ctx)
	return nil
}

func stepTwo(ctx workflow.Context) {
	workflow.ExecuteActivity(ctx, ActB)
}

// ActA and ActB are activity implementations (standard library context).
func ActA(ctx context.Context) error { return nil }
func ActB(ctx context.Context) error { return nil }
