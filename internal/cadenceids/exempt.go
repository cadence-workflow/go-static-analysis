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
	"go/types"

	"github.com/cadence-workflow/go-static-analysis/internal/suppress"
	"golang.org/x/tools/go/types/typeutil"
)

// BuildExemptSet returns the set of AST nodes within fd that are exempt from
// determinism rules because they are the sanctioned escape hatch: a function
// literal passed to workflow.SideEffect / MutableSideEffect (whose result is
// recorded in history) or to an activity/child-workflow boundary (whose body
// runs elsewhere).
//
// Only function-literal arguments are exempted — never ordinary expression
// arguments. So a non-deterministic value computed at the boundary itself, e.g.
// workflow.ExecuteActivity(ctx, Act, time.Now()), stays flagged.
func BuildExemptSet(fd *ast.FuncDecl, info *types.Info) *suppress.ExemptSet {
	s := suppress.NewExemptSet()
	if fd == nil || fd.Body == nil || info == nil {
		return s
	}
	ast.Inspect(fd.Body, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		callee, ok := typeutil.Callee(info, call).(*types.Func)
		if !ok || !AcceptsNonDeterministicParams(callee) {
			return true
		}
		for _, arg := range call.Args {
			if lit, ok := arg.(*ast.FuncLit); ok {
				s.Mark(lit)
			}
		}
		return true
	})
	return s
}
