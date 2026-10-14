// Copyright 2026 Uber Technologies, Inc.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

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

	var visit func(n ast.Node) bool
	visit = func(n ast.Node) bool {
		switch s := n.(type) {
		case *ast.GoStmt:
			emit(s, finding.ConcurrencyGo)
		case *ast.SelectStmt:
			// A native select; the workflow-safe equivalent is workflow.Selector,
			// which has no select keyword. Report the select once, then keep
			// inspecting each case body (a go statement, channel op, or nested
			// select there must still be reported) while skipping the clause's Comm
			// so its channel op is not double-reported as part of the select.
			emit(s, finding.ConcurrencySelect)
			for _, cl := range s.Body.List {
				if cc, ok := cl.(*ast.CommClause); ok {
					for _, st := range cc.Body {
						ast.Inspect(st, visit)
					}
				}
			}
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
	}
	ast.Inspect(rc.Decl.Body, visit)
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
