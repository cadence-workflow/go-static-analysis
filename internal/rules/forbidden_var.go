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
