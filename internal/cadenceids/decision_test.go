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
	"testing"

	"github.com/cadence-workflow/go-static-analysis/internal/cadenceids"
)

func TestClassifyDecision(t *testing.T) {
	pkg := loadCase(t, "decisionops")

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

	var got []cadenceids.Decision
	ast.Inspect(decl.Body, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		if d := cadenceids.ClassifyDecision(call, pkg.TypesInfo); d.Op != cadenceids.OpNone {
			got = append(got, d)
		}
		return true
	})

	const prefix = casePrefix + "decisionops."
	want := []cadenceids.Decision{
		{Op: cadenceids.OpActivity, Target: prefix + "ActA"},
		{Op: cadenceids.OpActivity, Target: "ActByName"},
		{Op: cadenceids.OpChildWorkflow, Target: prefix + "ChildWF"},
		{Op: cadenceids.OpTimer, Options: map[string]string{"duration": "5s"}},
		{Op: cadenceids.OpSleep, Options: map[string]string{"duration": "10m0s"}},
		{Op: cadenceids.OpGetVersion, Target: "change-1", Options: map[string]string{"min": "-1", "max": "1"}},
		// Marker/signal ops: presence and order always count; the constant string
		// argument (when there is one) supplies the stable identity.
		{Op: cadenceids.OpSideEffect},
		{Op: cadenceids.OpMutableSideEffect, Target: "marker-1"},
		{Op: cadenceids.OpMutableSideEffect, IsDynamic: true},
		{Op: cadenceids.OpSignalExternal, Target: "SignalName"},
		{Op: cadenceids.OpRequestCancelExternal},
	}

	if len(got) != len(want) {
		t.Fatalf("got %d decisions, want %d: %+v", len(got), len(want), got)
	}
	for i := range want {
		if got[i].Op != want[i].Op || got[i].Target != want[i].Target || got[i].IsDynamic != want[i].IsDynamic {
			t.Errorf("decision %d = {Op:%v Target:%q Dyn:%v}, want {Op:%v Target:%q Dyn:%v}",
				i, got[i].Op, got[i].Target, got[i].IsDynamic, want[i].Op, want[i].Target, want[i].IsDynamic)
		}
		for k, v := range want[i].Options {
			if got[i].Options[k] != v {
				t.Errorf("decision %d option %q = %q, want %q", i, k, got[i].Options[k], v)
			}
		}
	}
}

func TestAsGetVersion(t *testing.T) {
	pkg := loadCase(t, "decisionops")
	var found bool
	for _, f := range pkg.Syntax {
		ast.Inspect(f, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			gv, ok := cadenceids.AsGetVersion(call, pkg.TypesInfo)
			if !ok {
				return true
			}
			found = true
			if gv.ChangeID != "change-1" || gv.MinSupported != "-1" || gv.MaxSupported != "1" {
				t.Errorf("GetVersion extracted {%q,%q,%q}, want {change-1,-1,1}",
					gv.ChangeID, gv.MinSupported, gv.MaxSupported)
			}
			return true
		})
	}
	if !found {
		t.Fatal("no GetVersion call found")
	}
}
