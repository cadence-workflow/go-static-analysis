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
