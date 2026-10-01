// Copyright (c) 2026 Uber Technologies, Inc.
//
// Permission is hereby granted, free of charge, to any person obtaining a copy
// of this software and associated documentation files (the "Software"), to deal
// in the Software without restriction, including without limitation the rights
// to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
// copies of the Software, and to permit persons to whom the Software is
// furnished to do so, subject to the following conditions:
//
// The above copyright notice and this permission notice shall be included in
// all copies or substantial portions of the Software.
//
// THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
// IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
// FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
// AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
// LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
// OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN
// THE SOFTWARE.

package cadenceids

import (
	"go/ast"
	"go/constant"
	"go/types"
	"time"

	"golang.org/x/tools/go/types/typeutil"
)

// DecisionOp identifies a Cadence decision-emitting operation — a call that
// appends an entry to a workflow's recorded history and therefore must replay
// identically. This is the closed set from the Bucket 2 spec §2.1.
type DecisionOp int

const (
	// OpNone means the call is not a decision-emitting operation.
	OpNone DecisionOp = iota

	// Recognized by ClassifyDecision (spec-008 superset — first cut).
	OpActivity              // workflow.ExecuteActivity
	OpLocalActivity         // workflow.ExecuteLocalActivity
	OpChildWorkflow         // workflow.ExecuteChildWorkflow
	OpTimer                 // workflow.NewTimer
	OpSleep                 // workflow.Sleep
	OpGetVersion            // workflow.GetVersion
	OpSideEffect            // workflow.SideEffect
	OpMutableSideEffect     // workflow.MutableSideEffect
	OpSignalExternal        // workflow.SignalExternalWorkflow
	OpRequestCancelExternal // workflow.RequestCancelExternalWorkflow

	// Modeled for later cuts; NOT yet recognized by ClassifyDecision. These are
	// method calls on a Channel/Selector receiver rather than package-level
	// functions, so recognizing them needs receiver-type resolution.
	OpSignalReceive
	OpGo
	OpSelector
)

// String renders a stable, human-readable op name (used in messages and the
// cross-revision order key).
func (op DecisionOp) String() string {
	switch op {
	case OpActivity:
		return "ExecuteActivity"
	case OpLocalActivity:
		return "ExecuteLocalActivity"
	case OpChildWorkflow:
		return "ExecuteChildWorkflow"
	case OpTimer:
		return "NewTimer"
	case OpSleep:
		return "Sleep"
	case OpGetVersion:
		return "GetVersion"
	case OpSideEffect:
		return "SideEffect"
	case OpMutableSideEffect:
		return "MutableSideEffect"
	case OpSignalExternal:
		return "SignalExternalWorkflow"
	case OpRequestCancelExternal:
		return "RequestCancelExternalWorkflow"
	case OpSignalReceive:
		return "SignalReceive"
	case OpGo:
		return "Go"
	case OpSelector:
		return "Selector"
	default:
		return "None"
	}
}

// Decision is a classified decision-emitting call site. It captures only the
// history-affecting attributes (spec §2.1); input argument *values* are
// deliberately excluded because Cadence serializes them into the existing
// scheduled event and they do not change decision identity or order (spec §5.2).
type Decision struct {
	Op        DecisionOp
	Target    string            // stable identity: activity/child qualified name or string literal; changeID for GetVersion
	IsDynamic bool              // target/attributes not statically resolvable
	Options   map[string]string // history-affecting options only, normalized (e.g. timer "duration")
}

// GetVersionCall is a resolved workflow.GetVersion call site and its statically
// extractable arguments. Fields are empty strings when an argument is not a
// compile-time constant.
type GetVersionCall struct {
	Call         *ast.CallExpr
	ChangeID     string // arg 1 (the change identifier string)
	MinSupported string // arg 2 (workflow.Version)
	MaxSupported string // arg 3 (workflow.Version)
}

// ClassifyDecision resolves a call and, if it is a recognized decision-emitting
// operation, returns its classification. Non-decision calls return {Op: OpNone}.
// It resolves identity type-aware via typeutil.Callee — never by syntax.
func ClassifyDecision(call *ast.CallExpr, info *types.Info) Decision {
	callee, ok := typeutil.Callee(info, call).(*types.Func)
	if !ok {
		return Decision{Op: OpNone}
	}

	// Activity / local-activity / child-workflow boundaries.
	if IsActivityBoundaryCall(callee) {
		ab := ResolveBoundary(call, info)
		d := Decision{}
		switch ab.Kind {
		case KindActivity:
			d.Op = OpActivity
		case KindLocalActivity:
			d.Op = OpLocalActivity
		case KindChildWorkflow:
			d.Op = OpChildWorkflow
		default:
			return Decision{Op: OpNone}
		}
		d.Target, d.IsDynamic = boundaryTarget(ab, call, info)
		return d
	}

	path, name := pkgPathAndName(callee)
	if path != PkgWorkflow {
		return Decision{Op: OpNone}
	}
	switch name {
	case "NewTimer":
		return timerDecision(OpTimer, call, info, 1)
	case "Sleep":
		return timerDecision(OpSleep, call, info, 1)
	case "GetVersion":
		gv, ok := AsGetVersion(call, info)
		if !ok {
			return Decision{Op: OpGetVersion, IsDynamic: true}
		}
		d := Decision{
			Op:      OpGetVersion,
			Target:  gv.ChangeID,
			Options: map[string]string{"min": gv.MinSupported, "max": gv.MaxSupported},
		}
		if gv.ChangeID == "" {
			d.IsDynamic = true
		}
		return d
	case "SideEffect":
		// A marker with no statically stable identity: only its presence and
		// position in the sequence are history-affecting (spec §2.1).
		return Decision{Op: OpSideEffect}
	case "MutableSideEffect":
		return markerDecision(OpMutableSideEffect, call, info, 1)
	case "SignalExternalWorkflow":
		return markerDecision(OpSignalExternal, call, info, 3)
	case "RequestCancelExternalWorkflow":
		// The target workflow ID is a runtime value in practice, so like
		// SideEffect this op carries presence and order only.
		return Decision{Op: OpRequestCancelExternal}
	}
	return Decision{Op: OpNone}
}

// AsGetVersion reports whether call is a workflow.GetVersion call and, if so,
// extracts its statically-constant arguments. A non-constant argument yields an
// empty field (callers degrade to a warning rather than crashing — spec §6).
func AsGetVersion(call *ast.CallExpr, info *types.Info) (GetVersionCall, bool) {
	callee, ok := typeutil.Callee(info, call).(*types.Func)
	if !ok {
		return GetVersionCall{}, false
	}
	path, name := pkgPathAndName(callee)
	if path != PkgWorkflow || name != "GetVersion" {
		return GetVersionCall{}, false
	}
	gv := GetVersionCall{Call: call}
	if len(call.Args) >= 2 {
		gv.ChangeID, _ = stringConst(call.Args[1], info)
	}
	if len(call.Args) >= 3 {
		gv.MinSupported, _ = intConst(call.Args[2], info)
	}
	if len(call.Args) >= 4 {
		gv.MaxSupported, _ = intConst(call.Args[3], info)
	}
	return gv, true
}

// boundaryTarget returns the stable identity of an activity/child-workflow target
// and whether it is dynamic (not statically resolvable).
//
// When the target does not type-resolve to a func (a cross-package callee whose
// defining package did not load — common in GOPATH best-effort mode), it falls
// back to the target argument's SYNTACTIC name rather than collapsing to an
// anonymous "". The syntactic name is still reported as dynamic (it was not
// type-checked), but it makes a rename a visible identity change and shows the
// activity name in the tree instead of an empty target.
func boundaryTarget(ab ActivityBoundary, call *ast.CallExpr, info *types.Info) (string, bool) {
	if ab.TargetFn != nil {
		return QualifiedName(ab.TargetFn), false
	}
	if ab.IsString && len(call.Args) >= 2 {
		if s, ok := stringConst(call.Args[1], info); ok {
			return s, false
		}
	}
	if len(call.Args) >= 2 {
		if name := syntacticName(call.Args[1]); name != "" {
			return name, true
		}
	}
	return "", true
}

// syntacticName recovers a best-effort target identity from the target argument's
// syntax when type resolution failed. It returns the trailing identifier — the
// method/func name (e.g. "SyncRecent" from "w.svc.SyncRecent"), which is also
// what Cadence registers as the ActivityType — so an activity rename changes the
// identity while a receiver-variable rename does not. It returns "" when no plain
// name is syntactically present (e.g. an index expression or inline func literal),
// in which case the target remains anonymous.
func syntacticName(expr ast.Expr) string {
	switch e := expr.(type) {
	case *ast.Ident:
		return e.Name
	case *ast.SelectorExpr:
		return e.Sel.Name
	case *ast.ParenExpr:
		return syntacticName(e.X)
	case *ast.IndexExpr: // generic instantiation: Foo[T]
		return syntacticName(e.X)
	}
	return ""
}

// markerDecision classifies a marker/signal op whose stable identity is a
// constant string argument at argIdx — MutableSideEffect's marker id, or
// SignalExternalWorkflow's signal name. A non-constant argument yields an
// anonymous, dynamic decision (presence and order still count).
func markerDecision(op DecisionOp, call *ast.CallExpr, info *types.Info, argIdx int) Decision {
	if len(call.Args) <= argIdx {
		return Decision{Op: op, IsDynamic: true}
	}
	s, ok := stringConst(call.Args[argIdx], info)
	if !ok {
		return Decision{Op: op, IsDynamic: true}
	}
	return Decision{Op: op, Target: s}
}

// timerDecision classifies a NewTimer/Sleep call, extracting the duration (the
// only history-affecting attribute) at argIdx.
func timerDecision(op DecisionOp, call *ast.CallExpr, info *types.Info, argIdx int) Decision {
	d := Decision{Op: op, Options: map[string]string{}}
	if len(call.Args) <= argIdx {
		d.IsDynamic = true
		return d
	}
	if v, ok := durationConst(call.Args[argIdx], info); ok {
		d.Options["duration"] = v
	} else {
		d.IsDynamic = true
		d.Options["duration"] = "dynamic"
	}
	return d
}

// durationConst constant-folds a time.Duration expression to a canonical string
// (e.g. "5s"). Returns false when the expression is not a compile-time constant.
func durationConst(expr ast.Expr, info *types.Info) (string, bool) {
	tv, ok := info.Types[expr]
	if !ok || tv.Value == nil || tv.Value.Kind() != constant.Int {
		return "", false
	}
	n, ok := constant.Int64Val(tv.Value)
	if !ok {
		return "", false
	}
	return time.Duration(n).String(), true
}

// stringConst returns the constant string value of expr, if any.
func stringConst(expr ast.Expr, info *types.Info) (string, bool) {
	tv, ok := info.Types[expr]
	if !ok || tv.Value == nil || tv.Value.Kind() != constant.String {
		return "", false
	}
	return constant.StringVal(tv.Value), true
}

// intConst returns the canonical decimal string of expr's constant integer
// value, if any (workflow.DefaultVersion folds to "-1").
func intConst(expr ast.Expr, info *types.Info) (string, bool) {
	tv, ok := info.Types[expr]
	if !ok || tv.Value == nil || tv.Value.Kind() != constant.Int {
		return "", false
	}
	return tv.Value.String(), true
}
