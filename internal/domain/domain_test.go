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

package domain_test

import (
	"go/types"
	"reflect"
	"sort"
	"strings"
	"sync"
	"testing"

	"github.com/cadence-workflow/go-static-analysis/internal/domain"
	"github.com/cadence-workflow/go-static-analysis/internal/loader"
)

var (
	corpusOnce sync.Once
	corpus     map[string]domain.Source // import path -> type-checked package
	corpusErr  error
)

// loadCorpus loads every testdata case once, indexed by import path. The single
// load keeps the test within its timeout: the shared Cadence stub and stdlib are
// type-checked once, not once per case.
func loadCorpus(t *testing.T) map[string]domain.Source {
	t.Helper()
	corpusOnce.Do(func() {
		pkgs, err := loader.LoadGOPATH("../../testdata",
			"cases/basicwf",
			"cases/activityboundary",
			"cases/registered",
			"cases/falsepos",
			"cases/crosspkg/...",
		)
		if err != nil {
			corpusErr = err
			return
		}
		byPath := make(map[string]domain.Source, len(pkgs))
		for _, src := range loader.Sources(pkgs) {
			byPath[src.Pkg.Path()] = src
		}
		corpus = byPath
	})
	if corpusErr != nil {
		t.Fatalf("load corpus: %v", corpusErr)
	}
	return corpus
}

// compute runs the domain engine over the loaded case(s) matching pattern; a
// trailing "/..." also matches subpackages. Sources are sorted by import path so
// the engine's slice-order output stays deterministic.
func compute(t *testing.T, pattern string) *domain.Result {
	t.Helper()
	prefix := strings.TrimSuffix(pattern, "/...")
	recursive := prefix != pattern

	var srcs []domain.Source
	for path, src := range loadCorpus(t) {
		if path == prefix || (recursive && strings.HasPrefix(path, prefix+"/")) {
			srcs = append(srcs, src)
		}
	}
	if len(srcs) == 0 {
		t.Fatalf("pattern %q matched no package in loaded corpus", pattern)
	}
	sort.Slice(srcs, func(i, j int) bool { return srcs[i].Pkg.Path() < srcs[j].Pkg.Path() })

	r, err := (&domain.Engine{}).Compute(srcs)
	if err != nil {
		t.Fatalf("compute %s: %v", pattern, err)
	}
	return r
}

func domainNames(r *domain.Result) map[string]bool {
	out := map[string]bool{}
	for _, n := range r.DomainFuncs() {
		out[n.Fn.Name()] = true
	}
	return out
}

func funcByName(r *domain.Result, name string) *types.Func {
	for fn := range r.Nodes {
		if fn.Name() == name {
			return fn
		}
	}
	return nil
}

func TestDomain_BasicHelper(t *testing.T) {
	names := domainNames(compute(t, "cases/basicwf"))
	if !names["MyWorkflow"] {
		t.Error("MyWorkflow should be in domain")
	}
	if !names["pureHelper"] {
		t.Error("pureHelper (reachable, no ctx) should be in domain")
	}
	if names["notCalled"] {
		t.Error("notCalled should NOT be in domain")
	}
}

func TestDomain_ActivityBoundaryPruned(t *testing.T) {
	names := domainNames(compute(t, "cases/activityboundary"))
	if !names["MyWorkflow"] || !names["helper"] {
		t.Error("MyWorkflow and helper should be in domain")
	}
	if names["MyActivity"] {
		t.Error("MyActivity (activity target) must be pruned, not in domain")
	}
}

func TestDomain_RegisteredSeeds(t *testing.T) {
	names := domainNames(compute(t, "cases/registered"))
	if !names["RegWF"] {
		t.Error("RegWF should be a seed in domain")
	}
	if !names["DeprecatedWF"] {
		t.Error("DeprecatedWF (workflow.Register) should be a seed in domain")
	}
}

func TestDomain_FalsePositivesEmpty(t *testing.T) {
	r := compute(t, "cases/falsepos")
	if got := r.DomainFuncs(); len(got) != 0 {
		t.Errorf("expected empty domain, got %d funcs", len(got))
	}
}

func TestDomain_CrossPackage(t *testing.T) {
	names := domainNames(compute(t, "cases/crosspkg/..."))
	if !names["MyWorkflow"] {
		t.Error("crosspkg.MyWorkflow should be in domain")
	}
	if !names["Do"] {
		t.Error("helper.Do (cross-package) should be in domain")
	}
}

func TestDomain_SeedOf(t *testing.T) {
	r := compute(t, "cases/basicwf")
	wf := funcByName(r, "MyWorkflow")
	helper := funcByName(r, "pureHelper")
	notCalled := funcByName(r, "notCalled")
	if wf == nil || helper == nil {
		t.Fatal("MyWorkflow/pureHelper not found")
	}
	if got := r.SeedOf(helper); got != wf {
		t.Errorf("SeedOf(pureHelper) = %v, want MyWorkflow", got)
	}
	if got := r.SeedOf(wf); got != wf {
		t.Errorf("SeedOf(MyWorkflow) = %v, want itself", got)
	}
	if notCalled != nil { // notCalled is indexed in Nodes but not reachable from a seed
		if got := r.SeedOf(notCalled); got != nil {
			t.Errorf("SeedOf(notCalled) = %v, want nil (unreachable)", got)
		}
	}
}

func TestDomain_CallChain(t *testing.T) {
	r := compute(t, "cases/basicwf")
	helper := funcByName(r, "pureHelper")
	if helper == nil {
		t.Fatal("pureHelper not found")
	}
	chain := r.CallChain(helper)
	if len(chain) != 1 {
		t.Fatalf("want chain length 1 (MyWorkflow -> pureHelper), got %d", len(chain))
	}
	if chain[0].Callee != helper {
		t.Errorf("chain edge should target pureHelper, got %v", chain[0].Callee)
	}
}

func TestDomain_Deterministic(t *testing.T) {
	seedNames := func(r *domain.Result) []string {
		var out []string
		for _, fn := range r.Seeds {
			out = append(out, fn.Name())
		}
		return out
	}
	a := seedNames(compute(t, "cases/registered"))
	b := seedNames(compute(t, "cases/registered"))
	if !reflect.DeepEqual(a, b) {
		t.Errorf("seed order not deterministic: %v vs %v", a, b)
	}
}
