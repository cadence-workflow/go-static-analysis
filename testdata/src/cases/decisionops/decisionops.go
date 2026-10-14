// Package decisionops exercises ClassifyDecision across the spec-008-superset
// decision-emitting operations: activities (func + string target), child
// workflows, timers, sleep, GetVersion, and the marker/signal ops
// (SideEffect, MutableSideEffect, SignalExternalWorkflow,
// RequestCancelExternalWorkflow).
package decisionops

import (
	"context"
	"time"

	"go.uber.org/cadence/workflow"
)

func MyWorkflow(ctx workflow.Context) error {
	workflow.ExecuteActivity(ctx, ActA)
	workflow.ExecuteActivity(ctx, "ActByName")
	workflow.ExecuteChildWorkflow(ctx, ChildWF)
	workflow.NewTimer(ctx, 5*time.Second)
	_ = workflow.Sleep(ctx, 10*time.Minute)
	v := workflow.GetVersion(ctx, "change-1", workflow.DefaultVersion, 1)
	_ = v
	workflow.SideEffect(ctx, func(ctx workflow.Context) interface{} { return 42 })
	workflow.MutableSideEffect(ctx, "marker-1", nil, nil)
	workflow.MutableSideEffect(ctx, dynamicID(), nil, nil)
	workflow.SignalExternalWorkflow(ctx, "wf-id", "run-id", "SignalName", nil)
	workflow.RequestCancelExternalWorkflow(ctx, "wf-id", "run-id")
	return nil
}

// dynamicID stands in for a runtime-computed marker id (not a constant).
func dynamicID() string { return "" }

// ActCfg carries an activity name resolved at runtime (not a constant).
type ActCfg struct{ Name string }

// DynamicTargets exercises non-constant string activity targets: a local variable
// and a struct field. Neither is the activity type, so both resolve to an empty,
// dynamic target rather than the variable/field name.
func DynamicTargets(ctx workflow.Context, cfg ActCfg) error {
	actName := dynamicID()
	workflow.ExecuteActivity(ctx, actName)
	workflow.ExecuteActivity(ctx, cfg.Name)
	return nil
}

// ChildWF is a child workflow target.
func ChildWF(ctx workflow.Context) error { return nil }

// ActA is an activity implementation (standard library context).
func ActA(ctx context.Context) error { return nil }
