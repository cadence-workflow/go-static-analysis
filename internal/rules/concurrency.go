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

package rules

import (
	"go/ast"
	"go/token"
	"go/types"

	"github.com/cadence-workflow/go-static-analysis/internal/finding"
	"github.com/cadence-workflow/go-static-analysis/internal/ruleset"
)

// ConcurrencyRule flags native Go concurrency constructs (goroutines, channel
// operations, select) that must use the workflow-safe equivalents. Channel
// operations are discriminated by go/types (native *types.Chan vs. the
// workflow.Channel interface), so there is no name matching.
type ConcurrencyRule struct{}

func (ConcurrencyRule) ID() string { return "concurrency" }

func (r ConcurrencyRule) Check(rc ruleset.RuleContext) []finding.Finding {
	if rc.Decl == nil || rc.Decl.Body == nil {
		return nil
	}
	var out []finding.Finding
	emit := func(node ast.Node, kind string) {
		if rc.Ignore.Contains(node) || rc.Exempt.Contains(node) {
			return
		}
		out = append(out, finding.Finding{
			Target:   node.Pos(),
			Message:  "native concurrency (" + kind + ") is non-deterministic in workflow code",
			RuleID:   RuleConcurrency,
			Severity: finding.SeverityError,
			Chain:    []finding.Reason{finding.ReasonConcurrency{Kind: kind, Site: node.Pos()}},
		})
	}

	ast.Inspect(rc.Decl.Body, func(n ast.Node) bool {
		switch s := n.(type) {
		case *ast.GoStmt:
			emit(s, finding.ConcurrencyGo)
		case *ast.SelectStmt:
			// A native select; the workflow-safe equivalent is workflow.Selector,
			// which has no select keyword. Report once and skip its subtree so the
			// inner comm-clause channel ops are not double-reported.
			emit(s, finding.ConcurrencySelect)
			return false
		case *ast.SendStmt:
			if isNativeChan(rc.Info, s.Chan) {
				emit(s, finding.ConcurrencySend)
			}
		case *ast.UnaryExpr:
			if s.Op == token.ARROW && isNativeChan(rc.Info, s.X) {
				emit(s, finding.ConcurrencyRecv)
			}
		case *ast.RangeStmt:
			if isNativeChan(rc.Info, s.X) {
				emit(s, finding.ConcurrencyRange)
			}
		case *ast.CallExpr:
			switch builtinName(rc.Info, s) {
			case "make":
				if isNativeChanType(rc.Info.TypeOf(s)) {
					emit(s, finding.ConcurrencyMake)
				}
			case "close":
				if len(s.Args) == 1 && isNativeChan(rc.Info, s.Args[0]) {
					emit(s, finding.ConcurrencyClose)
				}
			}
		}
		return true
	})
	return out
}

// isNativeChan reports whether expr has a native channel type.
func isNativeChan(info *types.Info, expr ast.Expr) bool {
	if info == nil || expr == nil {
		return false
	}
	return isNativeChanType(info.TypeOf(expr))
}

func isNativeChanType(t types.Type) bool {
	if t == nil {
		return false
	}
	_, ok := types.Unalias(t).Underlying().(*types.Chan)
	return ok
}

// builtinName returns the name of the builtin a call invokes ("make", "close",
// ...), or "" if the call is not a builtin.
func builtinName(info *types.Info, call *ast.CallExpr) string {
	id, ok := call.Fun.(*ast.Ident)
	if !ok {
		return ""
	}
	if b, ok := info.Uses[id].(*types.Builtin); ok {
		return b.Name()
	}
	return ""
}
