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
