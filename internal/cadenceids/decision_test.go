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

// TestBoundaryTarget_NonConstantString guards that an activity scheduled by a
// non-constant string (a variable or a struct field) has no static identity: the
// trailing identifier is the variable/field name, not the activity type, so the
// target must be empty and dynamic rather than that name.
func TestBoundaryTarget_NonConstantString(t *testing.T) {
	pkg := loadCase(t, "decisionops")

	var decl *ast.FuncDecl
	for _, f := range pkg.Syntax {
		for _, d := range f.Decls {
			if fd, ok := d.(*ast.FuncDecl); ok && fd.Name.Name == "DynamicTargets" {
				decl = fd
			}
		}
	}
	if decl == nil {
		t.Fatal("DynamicTargets decl not found")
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

	if len(got) != 2 {
		t.Fatalf("got %d activity decisions, want 2: %+v", len(got), got)
	}
	for i, d := range got {
		if d.Op != cadenceids.OpActivity {
			t.Errorf("decision %d Op = %v, want OpActivity", i, d.Op)
		}
		if d.Target != "" {
			t.Errorf("decision %d Target = %q, want empty", i, d.Target)
		}
		if !d.IsDynamic {
			t.Errorf("decision %d IsDynamic = false, want true", i)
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
