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

package cadenceids_test

import (
	"go/ast"
	"go/types"
	"testing"

	"github.com/cadence-workflow/go-static-analysis/internal/cadenceids"
	"github.com/cadence-workflow/go-static-analysis/internal/loader"
	"golang.org/x/tools/go/packages"
	"golang.org/x/tools/go/types/typeutil"
)

const casePrefix = "cases/"

func loadCase(t *testing.T, name string) *packages.Package {
	t.Helper()
	pkgs, err := loader.LoadGOPATH("../../testdata", "cases/"+name)
	if err != nil {
		t.Fatalf("load %s: %v", name, err)
	}
	for _, p := range pkgs {
		if p.PkgPath == casePrefix+name {
			return p
		}
	}
	t.Fatalf("package %q not found among %d roots", casePrefix+name, len(pkgs))
	return nil
}

func lookupFunc(t *testing.T, pkg *packages.Package, name string) *types.Func {
	t.Helper()
	obj := pkg.Types.Scope().Lookup(name)
	fn, ok := obj.(*types.Func)
	if !ok {
		t.Fatalf("%s is not a *types.Func (got %T)", name, obj)
	}
	return fn
}

func TestIsWorkflowFunc(t *testing.T) {
	pkg := loadCase(t, "basicwf")
	if fn := lookupFunc(t, pkg, "MyWorkflow"); !cadenceids.IsWorkflowFunc(fn) {
		t.Error("MyWorkflow should be a workflow func")
	}
	if fn := lookupFunc(t, pkg, "pureHelper"); cadenceids.IsWorkflowFunc(fn) {
		t.Error("pureHelper (no workflow.Context) should NOT be a workflow func")
	}
	if fn := lookupFunc(t, pkg, "notCalled"); cadenceids.IsWorkflowFunc(fn) {
		t.Error("notCalled should NOT be a workflow func")
	}
}

func TestIsWorkflowContextType_AliasChain(t *testing.T) {
	pkg := loadCase(t, "basicwf")
	fn := lookupFunc(t, pkg, "MyWorkflow")
	ctxType := fn.Type().(*types.Signature).Params().At(0).Type()
	if !cadenceids.IsWorkflowContextType(ctxType) {
		t.Errorf("workflow.Context param not recognized (type %s)", ctxType)
	}
}

func TestFalsePositives(t *testing.T) {
	pkg := loadCase(t, "falsepos")

	// std context.Context param must not count as a workflow func.
	if fn := lookupFunc(t, pkg, "NotAWorkflow"); cadenceids.IsWorkflowFunc(fn) {
		t.Error("NotAWorkflow (std context.Context) wrongly detected as workflow func")
	}
	// std context.Context type must not be the workflow context.
	stdCtx := lookupFunc(t, pkg, "NotAWorkflow").Type().(*types.Signature).Params().At(0).Type()
	if cadenceids.IsWorkflowContextType(stdCtx) {
		t.Error("standard context.Context wrongly recognized as workflow.Context")
	}
	// A method named Now on a user type must not be a workflow func.
	clock := pkg.Types.Scope().Lookup("MyClock").Type().(*types.Named)
	var now *types.Func
	for i := 0; i < clock.NumMethods(); i++ {
		if m := clock.Method(i); m.Name() == "Now" {
			now = m
		}
	}
	if now == nil {
		t.Fatal("MyClock.Now not found")
	}
	if cadenceids.IsWorkflowFunc(now) {
		t.Error("MyClock.Now wrongly detected as workflow func")
	}
}

func TestFindRegistrations(t *testing.T) {
	pkg := loadCase(t, "registered")
	var regs []cadenceids.RegistrationCall
	for _, f := range pkg.Syntax {
		regs = append(regs, cadenceids.FindRegistrations(f, pkg.TypesInfo)...)
	}
	if len(regs) != 3 {
		t.Fatalf("want 3 registrations, got %d", len(regs))
	}
	targets := map[string]int{}
	for _, r := range regs {
		if r.Target != nil {
			targets[r.Target.Name()]++
		}
	}
	if targets["RegWF"] != 2 {
		t.Errorf("RegWF should be registered twice, got %d", targets["RegWF"])
	}
	if targets["DeprecatedWF"] != 1 {
		t.Errorf("DeprecatedWF should be registered once, got %d", targets["DeprecatedWF"])
	}
}

func TestResolveActivityBoundary(t *testing.T) {
	pkg := loadCase(t, "activityboundary")
	var got cadenceids.ActivityBoundary
	for _, f := range pkg.Syntax {
		ast.Inspect(f, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			if ab := cadenceids.ResolveBoundary(call, pkg.TypesInfo); ab.Kind != "" {
				got = ab
			}
			return true
		})
	}
	if got.Kind != cadenceids.KindActivity {
		t.Fatalf("want kind %q, got %q", cadenceids.KindActivity, got.Kind)
	}
	if got.TargetFn == nil || got.TargetFn.Name() != "MyActivity" {
		t.Errorf("want target MyActivity, got %v", got.TargetFn)
	}
}

func TestBuildExemptSet(t *testing.T) {
	pkg := loadCase(t, "sideeffect")

	// Locate MyWorkflow's FuncDecl.
	var decl *ast.FuncDecl
	for _, f := range pkg.Syntax {
		for _, d := range f.Decls {
			if fd, ok := d.(*ast.FuncDecl); ok && fd.Name.Name == "MyWorkflow" {
				decl = fd
			}
		}
	}
	if decl == nil {
		t.Fatal("MyWorkflow decl not found")
	}

	exempt := cadenceids.BuildExemptSet(decl, pkg.TypesInfo)

	// Independently determine which time.Now calls sit inside a func literal
	// (the SideEffect escape hatch), then check that exactly those are exempt.
	inFuncLit := map[*ast.CallExpr]bool{}
	all := map[*ast.CallExpr]bool{}
	ast.Inspect(decl.Body, func(n ast.Node) bool {
		lit, ok := n.(*ast.FuncLit)
		if !ok {
			return true
		}
		ast.Inspect(lit, func(m ast.Node) bool {
			if c, ok := m.(*ast.CallExpr); ok && isTimeNow(c, pkg.TypesInfo) {
				inFuncLit[c] = true
			}
			return true
		})
		return true
	})
	ast.Inspect(decl.Body, func(n ast.Node) bool {
		if c, ok := n.(*ast.CallExpr); ok && isTimeNow(c, pkg.TypesInfo) {
			all[c] = true
		}
		return true
	})

	if len(all) != 2 {
		t.Fatalf("expected 2 time.Now sites, got %d", len(all))
	}
	for call := range all {
		want := inFuncLit[call]
		if got := exempt.Contains(call); got != want {
			t.Errorf("time.Now (inFuncLit=%v): exempt=%v, want %v", want, got, want)
		}
	}
}

func isTimeNow(call *ast.CallExpr, info *types.Info) bool {
	fn, ok := typeutil.Callee(info, call).(*types.Func)
	if !ok || fn.Pkg() == nil {
		return false
	}
	return fn.Pkg().Path() == "time" && fn.Name() == "Now"
}
