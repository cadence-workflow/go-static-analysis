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
	"go/token"
	"go/types"

	"golang.org/x/tools/go/types/typeutil"
)

// Activity-boundary kinds.
const (
	KindActivity      = "activity"
	KindLocalActivity = "localactivity"
	KindChildWorkflow = "childworkflow"
)

// ActivityBoundary describes a resolved ExecuteActivity / ExecuteLocalActivity /
// ExecuteChildWorkflow call. The workflow domain must not descend into the
// target (activities run elsewhere; child workflows are separate seeds).
type ActivityBoundary struct {
	Call     *ast.CallExpr
	Kind     string      // one of Kind*
	TargetFn *types.Func // resolved iff the target arg statically names a func; else nil
	IsString bool        // true if the target arg is a string (name-based scheduling)
}

// IsActivityBoundaryCall reports whether callee is one of the three
// domain-boundary functions in the workflow package.
func IsActivityBoundaryCall(callee *types.Func) bool {
	path, name := pkgPathAndName(callee)
	if path != PkgWorkflow {
		return false
	}
	switch name {
	case "ExecuteActivity", "ExecuteLocalActivity", "ExecuteChildWorkflow":
		return true
	}
	return false
}

// ResolveBoundary inspects a boundary call's target argument (the 2nd arg) and
// classifies it. If the call is not an activity boundary, Kind is "".
func ResolveBoundary(call *ast.CallExpr, info *types.Info) ActivityBoundary {
	ab := ActivityBoundary{Call: call}

	callee, _ := typeutil.Callee(info, call).(*types.Func)
	if !IsActivityBoundaryCall(callee) {
		return ab
	}
	switch callee.Name() {
	case "ExecuteActivity":
		ab.Kind = KindActivity
	case "ExecuteLocalActivity":
		ab.Kind = KindLocalActivity
	case "ExecuteChildWorkflow":
		ab.Kind = KindChildWorkflow
	}

	if len(call.Args) < 2 {
		return ab
	}
	target := call.Args[1]

	// String literal target?
	if bl, ok := target.(*ast.BasicLit); ok && bl.Kind == token.STRING {
		ab.IsString = true
		return ab
	}
	// String-typed target (named string, const, etc.)?
	if tv, ok := info.Types[target]; ok && tv.Type != nil {
		if b, ok := tv.Type.Underlying().(*types.Basic); ok && b.Info()&types.IsString != 0 {
			ab.IsString = true
			return ab
		}
	}
	// Statically named function value?
	if obj := resolveFuncObject(target, info); obj != nil {
		if fn, ok := obj.(*types.Func); ok {
			ab.TargetFn = fn
		}
	}
	return ab
}
