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

package skeleton_test

import (
	"go/ast"
	"go/types"
	"testing"

	"github.com/cadence-workflow/go-static-analysis/internal/cadenceids"
	"github.com/cadence-workflow/go-static-analysis/internal/domain"
	"github.com/cadence-workflow/go-static-analysis/internal/loader"
	"github.com/cadence-workflow/go-static-analysis/internal/skeleton"
	"golang.org/x/tools/go/packages"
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
	t.Fatalf("package %q not found", casePrefix+name)
	return nil
}

func findDecl(pkg *packages.Package, name string) (*ast.FuncDecl, *types.Info) {
	for _, f := range pkg.Syntax {
		for _, d := range f.Decls {
			if fd, ok := d.(*ast.FuncDecl); ok && fd.Name.Name == name {
				return fd, pkg.TypesInfo
			}
		}
	}
	return nil, nil
}

// TestExtractDecl_GateShape checks intraprocedural extraction: decision order,
// version-gate recognition, and branch ordering (default first, versioned second).
func TestExtractDecl_GateShape(t *testing.T) {
	pkg := loadCase(t, "gatecase")
	decl, info := findDecl(pkg, "MyWorkflow")
	if decl == nil {
		t.Fatal("MyWorkflow not found")
	}
	root := skeleton.ExtractDecl(decl, info)

	if root.Kind != skeleton.NodeSeq || len(root.Children) != 3 {
		t.Fatalf("root: kind=%v children=%d, want NodeSeq/3", root.Kind, len(root.Children))
	}

	// child 0: ExecuteActivity(ActA)
	c0 := root.Children[0]
	if c0.Kind != skeleton.NodeDecision || c0.Decision.Op != cadenceids.OpActivity ||
		c0.Decision.Target != casePrefix+"gatecase.ActA" {
		t.Errorf("child0 = %+v, want decision ActA", c0)
	}

	// child 1: version gate "add-b" with [defaultSeq(empty), versionedSeq(ActB)]
	c1 := root.Children[1]
	if c1.Kind != skeleton.NodeGate || c1.Gate == nil || c1.Gate.ChangeID != "add-b" {
		t.Fatalf("child1 = %+v, want NodeGate add-b", c1)
	}
	if len(c1.Children) != 2 {
		t.Fatalf("gate children = %d, want 2", len(c1.Children))
	}
	if len(c1.Children[0].Children) != 0 {
		t.Errorf("default branch should be empty, got %d children", len(c1.Children[0].Children))
	}
	ver := c1.Children[1]
	if len(ver.Children) != 1 || ver.Children[0].Kind != skeleton.NodeDecision ||
		ver.Children[0].Decision.Target != casePrefix+"gatecase.ActB" {
		t.Errorf("versioned branch = %+v, want single ActB decision", ver)
	}

	// child 2: Sleep 30s
	c2 := root.Children[2]
	if c2.Kind != skeleton.NodeDecision || c2.Decision.Op != cadenceids.OpSleep ||
		c2.Decision.Options["duration"] != "30s" {
		t.Errorf("child2 = %+v, want decision Sleep 30s", c2)
	}
}

// TestExtractDecl_GateBranchOrder checks that the default-version arm is always
// stored at child[0] and the versioned arm at child[1], for comparison operators
// and operand orders that the naive "then is versioned for >=" rule got wrong:
// <, <=, >= DefaultVersion, and a swapped operand. alignChildren pairs arms by
// index, so a wrong order cross-aligns revisions and invents spurious findings.
func TestExtractDecl_GateBranchOrder(t *testing.T) {
	pkg := loadCase(t, "gatecase")
	for _, fn := range []string{"GateLess", "GateLessEqDefault", "GateGeqDefault", "GateSwapped"} {
		t.Run(fn, func(t *testing.T) {
			decl, info := findDecl(pkg, fn)
			if decl == nil {
				t.Fatalf("%s not found", fn)
			}
			root := skeleton.ExtractDecl(decl, info)
			gate := root.Children[1] // child[0] is ActA, child[1] is the gate
			if gate.Kind != skeleton.NodeGate {
				t.Fatalf("child1 kind=%v, want NodeGate", gate.Kind)
			}
			if len(gate.Children) != 2 {
				t.Fatalf("gate children=%d, want 2", len(gate.Children))
			}
			if len(gate.Children[0].Children) != 0 {
				t.Errorf("default arm (child[0]) should be empty, got %d children", len(gate.Children[0].Children))
			}
			ver := gate.Children[1]
			if len(ver.Children) != 1 || ver.Children[0].Kind != skeleton.NodeDecision ||
				ver.Children[0].Decision.Target != casePrefix+"gatecase.ActB" {
				t.Errorf("versioned arm (child[1]) = %+v, want single ActB decision", ver)
			}
		})
	}
}

// TestExtractDecl_GateRecognition covers the two condition shapes that a naive
// reading of the if-statement misses — a gate variable bound in an enclosing block,
// and a version comparison that is one conjunct of a compound condition — plus the
// `||` negative control, which must NOT be credited as a gate.
func TestExtractDecl_GateRecognition(t *testing.T) {
	pkg := loadCase(t, "gatecase")

	tests := []struct {
		name     string
		fn       string
		path     []int // child indices from the root to the node under test
		wantKind skeleton.NodeKind
		wantID   string // expected Gate.ChangeID; empty when wantKind is not NodeGate
		wantKey  string // expected CallKey; only checked when non-empty
	}{
		{
			name:     "gate var bound in enclosing block",
			fn:       "NestedGate",
			path:     []int{1, 0, 0}, // if cond -> then seq -> gate
			wantKind: skeleton.NodeGate,
			wantID:   "nested",
		},
		{
			name:     "version comparison as a conjunct",
			fn:       "CompoundGate",
			path:     []int{1},
			wantKind: skeleton.NodeGate,
			wantID:   "compound",
		},
		{
			name:     "disjunction is not a gate",
			fn:       "OrIsNotGate",
			path:     []int{1},
			wantKind: skeleton.NodeIf,
		},
		{
			// The closure body must be descended into, and keyed by the variable
			// it is bound to so it aligns across revisions.
			name:     "closure bound to a local is keyed by variable name",
			fn:       "ClosureDecision",
			path:     []int{1},
			wantKind: skeleton.NodeClosure,
			wantKey:  "handle",
		},
		{
			name:     "decision inside a closure is reached",
			fn:       "ClosureDecision",
			path:     []int{1, 0, 0}, // closure -> body seq -> decision
			wantKind: skeleton.NodeDecision,
		},
		{
			// The b3d335763581 shape: the gate is bound AND tested inside the literal.
			name:     "gate bound inside a closure",
			fn:       "ClosureGate",
			path:     []int{0, 0, 0}, // closure -> body seq -> gate
			wantKind: skeleton.NodeGate,
			wantID:   "in-closure",
		},
		{
			// Proves gate scope survives capture: the closure's `v` is the same
			// types.Object as the outer binding, so threading the map is enough.
			name:     "gate captured from the enclosing scope",
			fn:       "CapturedGate",
			path:     []int{0, 0, 0},
			wantKind: skeleton.NodeGate,
			wantID:   "captured",
		},
		{
			// No variable to name it, and argument 0 is itself a call — the key
			// must still come from the registration call, not the nested one.
			name:     "inline callback is keyed by callee and arg index",
			fn:       "InlineCallbackClosure",
			path:     []int{0},
			wantKind: skeleton.NodeClosure,
			wantKey:  "AddReceive#1",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			decl, info := findDecl(pkg, tt.fn)
			if decl == nil {
				t.Fatalf("%s not found", tt.fn)
			}
			n := skeleton.ExtractDecl(decl, info)
			for i, idx := range tt.path {
				if idx >= len(n.Children) {
					t.Fatalf("path step %d: child %d of %v out of range (%d children)",
						i, idx, n.Kind, len(n.Children))
				}
				n = n.Children[idx]
			}
			if n.Kind != tt.wantKind {
				t.Fatalf("node kind = %v, want %v", n.Kind, tt.wantKind)
			}
			if tt.wantKey != "" && n.CallKey != tt.wantKey {
				t.Errorf("CallKey = %q, want %q", n.CallKey, tt.wantKey)
			}
			if tt.wantID == "" {
				return
			}
			if n.Gate == nil || n.Gate.ChangeID != tt.wantID {
				t.Errorf("gate = %+v, want ChangeID %q", n.Gate, tt.wantID)
			}
		})
	}
}

// TestExtractDecl_SideEffectClosureNotDescended is the negative control for the
// closure descent: the func literal passed to workflow.SideEffect is the marker
// payload, not a decision sequence. Descending into it would double-count the
// marker's contents, so cadenceids.BuildExemptSet must keep it out of the tree
// even though every other literal is now entered.
func TestExtractDecl_SideEffectClosureNotDescended(t *testing.T) {
	pkg := loadCase(t, "gatecase")
	decl, info := findDecl(pkg, "SideEffectClosureNotDescended")
	if decl == nil {
		t.Fatal("SideEffectClosureNotDescended not found")
	}
	root := skeleton.ExtractDecl(decl, info)
	if len(root.Children) != 1 {
		t.Fatalf("root children = %d, want exactly 1 (the SideEffect decision); "+
			"an extra child means the exempt literal was descended into: %+v",
			len(root.Children), root.Children)
	}
	c := root.Children[0]
	if c.Kind != skeleton.NodeDecision || c.Decision.Op != cadenceids.OpSideEffect {
		t.Errorf("child0 = %+v, want SideEffect decision", c)
	}
}

// TestExtract_Inlining checks interprocedural inlining: stepTwo's ActB decision
// is inlined (as a NodeCall child) in order after the workflow's own ActA.
func TestExtract_Inlining(t *testing.T) {
	pkg := loadCase(t, "vgtwohop")
	res, err := (&domain.Engine{}).Compute(loader.Sources([]*packages.Package{pkg}))
	if err != nil {
		t.Fatalf("compute: %v", err)
	}
	declInfo := map[*ast.FuncDecl]*types.Info{}
	for _, f := range pkg.Syntax {
		for _, d := range f.Decls {
			if fd, ok := d.(*ast.FuncDecl); ok {
				declInfo[fd] = pkg.TypesInfo
			}
		}
	}

	skels := skeleton.Extract(res, declInfo)
	wf := skels[casePrefix+"vgtwohop.MyWorkflow"]
	if wf == nil {
		t.Fatalf("MyWorkflow skeleton not found; have %d", len(skels))
	}
	root := wf.Root
	if len(root.Children) != 2 {
		t.Fatalf("root children = %d, want 2: %+v", len(root.Children), root.Children)
	}
	if root.Children[0].Kind != skeleton.NodeDecision ||
		root.Children[0].Decision.Target != casePrefix+"vgtwohop.ActA" {
		t.Errorf("child0 = %+v, want ActA decision", root.Children[0])
	}
	call := root.Children[1]
	if call.Kind != skeleton.NodeCall || call.CallKey != casePrefix+"vgtwohop.stepTwo" {
		t.Fatalf("child1 = %+v, want NodeCall stepTwo", call)
	}
	if len(call.Children) != 1 {
		t.Fatalf("call should have 1 child (inlined body), got %d", len(call.Children))
	}
	inlined := call.Children[0]
	if len(inlined.Children) != 1 || inlined.Children[0].Kind != skeleton.NodeDecision ||
		inlined.Children[0].Decision.Target != casePrefix+"vgtwohop.ActB" {
		t.Errorf("inlined stepTwo = %+v, want single ActB decision", inlined)
	}
}
