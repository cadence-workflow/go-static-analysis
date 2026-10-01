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

	"github.com/cadence-workflow/go-static-analysis/internal/finding"
	"github.com/cadence-workflow/go-static-analysis/internal/ruleset"
)

// ForbiddenVarRule flags reads of non-deterministic package-level variables
// (crypto/rand.Reader, os.Stdin/Stdout/Stderr, os.Args) by resolved identity.
type ForbiddenVarRule struct{}

func (ForbiddenVarRule) ID() string { return "forbidden-var" }

func (ForbiddenVarRule) Check(rc ruleset.RuleContext) []finding.Finding {
	if rc.Decl == nil || rc.Decl.Body == nil {
		return nil
	}
	var out []finding.Finding
	ast.Inspect(rc.Decl.Body, func(n ast.Node) bool {
		id, ok := n.(*ast.Ident)
		if !ok {
			return true
		}
		if rc.Ignore.Contains(id) || rc.Exempt.Contains(id) {
			return true
		}
		v, ok := rc.Info.Uses[id].(*types.Var)
		if !ok || v.Pkg() == nil {
			return true
		}
		key := v.Pkg().Path() + "." + v.Name()
		meta, ok := forbiddenVars[key]
		if !ok {
			return true
		}
		out = append(out, finding.Finding{
			Target:   id.Pos(),
			Message:  key + " is non-deterministic in workflow code",
			RuleID:   meta.RuleID,
			Severity: meta.Severity,
			Chain:    []finding.Reason{finding.ReasonVarAccess{Var: v, Site: id.Pos()}},
		})
		return true
	})
	return out
}
