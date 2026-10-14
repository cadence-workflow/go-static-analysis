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
	"go/token"

	"github.com/cadence-workflow/go-static-analysis/internal/finding"
	"github.com/cadence-workflow/go-static-analysis/internal/ruleset"
)

// Run executes every rule in reg against rc, enriches each finding with the
// interprocedural call chain from the workflow entry point, and deduplicates
// findings that share a (RuleID, Target) — e.g. a construct visited by more than
// one rule pass. The returned findings are in rule-registration order.
func Run(reg *ruleset.Registry, rc ruleset.RuleContext) []finding.Finding {
	raw := reg.Run(rc)
	out := make([]finding.Finding, 0, len(raw))
	seen := make(map[dedupKey]bool)
	for i := range raw {
		f := raw[i]
		enrich(rc, &f)
		k := dedupKey{f.RuleID, f.Target}
		if seen[k] {
			continue
		}
		seen[k] = true
		out = append(out, f)
	}
	return out
}

type dedupKey struct {
	ruleID string
	target token.Pos
}

// enrich sets f.Workflow to the seed the finding traces back to and prepends the
// workflow->helper->...->f call chain (as ReasonFuncCall links) ahead of the
// rule's own leaf reason(s).
func enrich(rc ruleset.RuleContext, f *finding.Finding) {
	if rc.Domain == nil || rc.Fn == nil {
		return
	}
	f.Workflow = rc.Domain.SeedOf(rc.Fn)
	edges := rc.Domain.CallChain(rc.Fn)
	if len(edges) == 0 {
		return
	}
	prefix := make([]finding.Reason, 0, len(edges))
	for _, e := range edges {
		prefix = append(prefix, finding.ReasonFuncCall{Callee: e.Callee, Site: e.Pos})
	}
	f.Chain = append(prefix, f.Chain...)
}
