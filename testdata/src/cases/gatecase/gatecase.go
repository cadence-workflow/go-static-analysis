// Package gatecase exercises intraprocedural skeleton extraction and version-gate
// recognition: an activity, then a GetVersion gate whose versioned branch adds a
// second activity, then a timer.
package gatecase

import (
	"context"
	"time"

	"go.uber.org/cadence/workflow"
)

func MyWorkflow(ctx workflow.Context) error {
	workflow.ExecuteActivity(ctx, ActA)
	v := workflow.GetVersion(ctx, "add-b", workflow.DefaultVersion, 1)
	if v == workflow.DefaultVersion {
		// old behavior: no second activity
	} else {
		workflow.ExecuteActivity(ctx, ActB)
	}
	_ = workflow.Sleep(ctx, 30*time.Second)
	return nil
}

// ActA and ActB are activity implementations (standard library context).
func ActA(ctx context.Context) error { return nil }
func ActB(ctx context.Context) error { return nil }

// NestedGate binds the gate variable at function level but tests it inside an
// unrelated enclosing if — the gate scope must reach nested blocks.
func NestedGate(ctx workflow.Context, cond bool) error {
	workflow.ExecuteActivity(ctx, ActA)
	v := workflow.GetVersion(ctx, "nested", workflow.DefaultVersion, 1)
	if cond {
		if v >= 1 {
			workflow.ExecuteActivity(ctx, ActB)
		}
	}
	return nil
}

// CompoundGate guards the new decision with `v >= 1 && flag`. In-flight runs replay
// with v == DefaultVersion and can never enter the branch, so it is a real gate.
func CompoundGate(ctx workflow.Context, flag bool) error {
	workflow.ExecuteActivity(ctx, ActA)
	v := workflow.GetVersion(ctx, "compound", workflow.DefaultVersion, 1)
	if v >= 1 && flag {
		workflow.ExecuteActivity(ctx, ActB)
	}
	return nil
}

// OrIsNotGate is the negative control: with `||` the branch can execute while the
// version comparison is false, so it gates nothing and must stay a plain NodeIf.
func OrIsNotGate(ctx workflow.Context, flag bool) error {
	workflow.ExecuteActivity(ctx, ActA)
	v := workflow.GetVersion(ctx, "or", workflow.DefaultVersion, 1)
	if v >= 1 || flag {
		workflow.ExecuteActivity(ctx, ActB)
	}
	return nil
}

// ClosureDecision holds a decision inside a func literal bound to a local. This
// is the dominant real-world shape (a handler assigned to a variable and later
// registered or called), so the closure node keys on the variable name.
func ClosureDecision(ctx workflow.Context) error {
	workflow.ExecuteActivity(ctx, ActA)
	handle := func() {
		workflow.ExecuteActivity(ctx, ActB)
	}
	handle()
	return nil
}

// ClosureGate binds AND tests a gate entirely inside a closure — the shape of
// commit b3d335763581, where the whole decision sequence lives in a literal.
func ClosureGate(ctx workflow.Context) error {
	handle := func() {
		v := workflow.GetVersion(ctx, "in-closure", workflow.DefaultVersion, 1)
		if v >= 1 {
			workflow.ExecuteActivity(ctx, ActB)
		}
	}
	handle()
	return nil
}

// CapturedGate binds the gate OUTSIDE the closure and tests it inside. A captured
// variable is the same types.Object as the outer binding, so threading the gate
// map into the literal body is all that is needed — no name-based reasoning.
func CapturedGate(ctx workflow.Context) error {
	v := workflow.GetVersion(ctx, "captured", workflow.DefaultVersion, 1)
	handle := func() {
		if v >= 1 {
			workflow.ExecuteActivity(ctx, ActB)
		}
	}
	handle()
	return nil
}

// InlineCallbackClosure passes the literal inline to a selector registration, so
// there is no variable to name it. The key falls back to the syntactic callee
// name plus argument index: "AddReceive#1".
func InlineCallbackClosure(ctx workflow.Context) error {
	s := workflow.NewSelector(ctx)
	s.AddReceive(workflow.GetSignalChannel(ctx, "sig"), func(c workflow.Channel, more bool) {
		workflow.ExecuteActivity(ctx, ActB)
	})
	s.Select(ctx)
	return nil
}

// SideEffectClosureNotDescended is the negative control for the exemption. The
// literal is the SideEffect marker payload, not a decision sequence, so it must
// stay unvisited — the tree gets a SideEffect decision and nothing from inside.
func SideEffectClosureNotDescended(ctx workflow.Context) error {
	workflow.SideEffect(ctx, func(ctx workflow.Context) interface{} {
		workflow.ExecuteActivity(ctx, ActB)
		return nil
	})
	return nil
}
