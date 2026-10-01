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

package rules_test

import (
	"testing"

	"github.com/cadence-workflow/go-static-analysis/internal/domain"
	"github.com/cadence-workflow/go-static-analysis/internal/finding"
	"github.com/cadence-workflow/go-static-analysis/internal/loader"
	"github.com/cadence-workflow/go-static-analysis/internal/rules"
	"github.com/cadence-workflow/go-static-analysis/internal/ruleset"
	"golang.org/x/tools/go/packages"
)

func TestRun_TwoHopChain(t *testing.T) {
	pkgs, err := loader.LoadGOPATH("../../testdata", "cases/twohop")
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	root := pkgs[0]
	res, err := (&domain.Engine{}).Compute(loader.Sources(pkgs))
	if err != nil {
		t.Fatalf("compute: %v", err)
	}

	var node *domain.FuncNode
	for _, n := range res.DomainFuncs() {
		if n.Fn.Name() == "level2" {
			node = n
		}
	}
	if node == nil {
		t.Fatal("level2 not in domain")
	}

	rc := ruleset.RuleContext{
		Fn:     node.Fn,
		Decl:   node.Decl,
		Info:   root.TypesInfo,
		Fset:   root.Fset,
		Domain: res,
	}
	got := rules.Run(rules.AntipatternRegistry(), rc)
	if len(got) != 1 {
		t.Fatalf("want 1 finding in level2, got %d: %v", len(got), render(got, root))
	}
	f := got[0]
	if f.RuleID != rules.RuleTime {
		t.Errorf("RuleID = %q, want %q", f.RuleID, rules.RuleTime)
	}
	if f.Workflow == nil || f.Workflow.Name() != "MyWorkflow" {
		t.Errorf("Workflow = %v, want MyWorkflow", f.Workflow)
	}
	// Chain: calls level1 -> calls level2 -> declared time.Now.
	if len(f.Chain) != 3 {
		t.Fatalf("chain length = %d, want 3: %s", len(f.Chain), f.Render(root.Fset))
	}
	if c0, ok := f.Chain[0].(finding.ReasonFuncCall); !ok || c0.Callee.Name() != "level1" {
		t.Errorf("chain[0] = %v, want ReasonFuncCall(level1)", f.Chain[0])
	}
	if c1, ok := f.Chain[1].(finding.ReasonFuncCall); !ok || c1.Callee.Name() != "level2" {
		t.Errorf("chain[1] = %v, want ReasonFuncCall(level2)", f.Chain[1])
	}
	if _, ok := f.Chain[2].(finding.ReasonDecl); !ok {
		t.Errorf("chain[2] = %v, want ReasonDecl(time.Now)", f.Chain[2])
	}
}

func render(fs []finding.Finding, p *packages.Package) string {
	out := ""
	for i := range fs {
		out += fs[i].Render(p.Fset)
	}
	return out
}
