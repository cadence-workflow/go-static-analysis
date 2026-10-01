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

// MapRangeRule flags `for k := range m` over a map, whose iteration order Go
// randomizes. It is a warning by default (spec §4.4/§8): only dangerous when the
// order influences decisions or output, which is not statically decided here.
type MapRangeRule struct{}

func (MapRangeRule) ID() string { return "map-range" }

func (MapRangeRule) Check(rc ruleset.RuleContext) []finding.Finding {
	if rc.Decl == nil || rc.Decl.Body == nil {
		return nil
	}
	var out []finding.Finding
	ast.Inspect(rc.Decl.Body, func(n ast.Node) bool {
		rng, ok := n.(*ast.RangeStmt)
		if !ok {
			return true
		}
		if rc.Ignore.Contains(rng) || rc.Exempt.Contains(rng) {
			return true
		}
		if !isMapType(rc.Info.TypeOf(rng.X)) {
			return true
		}
		out = append(out, finding.Finding{
			Target:   rng.Pos(),
			Message:  "ranging over a map has non-deterministic iteration order",
			RuleID:   RuleMapIteration,
			Severity: finding.SeverityWarning,
			Chain:    []finding.Reason{finding.ReasonMapRange{Site: rng.Pos()}},
		})
		return true
	})
	return out
}

func isMapType(t types.Type) bool {
	if t == nil {
		return false
	}
	_, ok := types.Unalias(t).Underlying().(*types.Map)
	return ok
}
