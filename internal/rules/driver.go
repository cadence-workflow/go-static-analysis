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
