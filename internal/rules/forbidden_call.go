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
	"go/types"

	"github.com/cadence-workflow/go-static-analysis/internal/cadenceids"
	"github.com/cadence-workflow/go-static-analysis/internal/finding"
	"github.com/cadence-workflow/go-static-analysis/internal/ruleset"
	"golang.org/x/tools/go/types/typeutil"
)

// ForbiddenCallRule flags calls to non-deterministic functions (time.*, rand.*,
// os.Getenv, ...) resolved by fully-qualified identity, not by name.
type ForbiddenCallRule struct{}

func (ForbiddenCallRule) ID() string { return "forbidden-call" }

func (ForbiddenCallRule) Check(rc ruleset.RuleContext) []finding.Finding {
	if rc.Decl == nil || rc.Decl.Body == nil {
		return nil
	}
	var out []finding.Finding
	ast.Inspect(rc.Decl.Body, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		if rc.Ignore.Contains(call) || rc.Exempt.Contains(call) {
			return true
		}
		callee, ok := typeutil.Callee(rc.Info, call).(*types.Func)
		if !ok {
			return true
		}
		qn := cadenceids.QualifiedName(callee)
		meta, ok := forbiddenCallMeta(qn, rc.Config)
		if !ok {
			return true
		}
		out = append(out, finding.Finding{
			Target:   call.Pos(),
			Message:  meta.message(qn),
			RuleID:   meta.RuleID,
			Severity: meta.Severity,
			Chain:    []finding.Reason{finding.ReasonDecl{Obj: callee, Site: call.Pos()}},
		})
		return true
	})
	return out
}
