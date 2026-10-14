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
// cfg may add project-specific escape hatches: a function named in its
// accepts_nondet_params list is treated exactly like the built-in ones, so a team
// can mark its own SideEffect-style wrapper. cfg may be nil.
//
// Only function-literal arguments are exempted — never ordinary expression
// arguments. So a non-deterministic value computed at the boundary itself, e.g.
// workflow.ExecuteActivity(ctx, Act, time.Now()), stays flagged.
func BuildExemptSet(fd *ast.FuncDecl, info *types.Info, cfg *suppress.Config) *suppress.ExemptSet {
	s := suppress.NewExemptSet()
	if fd == nil || fd.Body == nil || info == nil {
		return s
	}
	var extra map[string]bool
	if cfg != nil && len(cfg.AcceptsNonDetParams) > 0 {
		extra = make(map[string]bool, len(cfg.AcceptsNonDetParams))
		for _, qn := range cfg.AcceptsNonDetParams {
			extra[qn] = true
		}
	}
	ast.Inspect(fd.Body, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		callee, ok := typeutil.Callee(info, call).(*types.Func)
		if !ok {
			return true
		}
		if !AcceptsNonDeterministicParams(callee) && !extra[QualifiedName(callee)] {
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
