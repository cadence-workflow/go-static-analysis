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

package versiongate_test

import (
	"testing"

	"github.com/cadence-workflow/go-static-analysis/internal/cadenceids"
	"github.com/cadence-workflow/go-static-analysis/internal/skeleton"
	"github.com/cadence-workflow/go-static-analysis/internal/versiongate"
)

// --- skeleton builders --------------------------------------------------------

func act(target string) *skeleton.Node {
	return &skeleton.Node{Kind: skeleton.NodeDecision, Decision: &cadenceids.Decision{Op: cadenceids.OpActivity, Target: target}}
}

func timer(dur string) *skeleton.Node {
	return &skeleton.Node{Kind: skeleton.NodeDecision, Decision: &cadenceids.Decision{Op: cadenceids.OpTimer, Options: map[string]string{"duration": dur}}}
}

func seq(children ...*skeleton.Node) *skeleton.Node {
	return &skeleton.Node{Kind: skeleton.NodeSeq, Children: children}
}

func gate(changeID string, def, ver *skeleton.Node) *skeleton.Node {
	return &skeleton.Node{Kind: skeleton.NodeGate, Gate: &skeleton.GateInfo{ChangeID: changeID}, Children: []*skeleton.Node{def, ver}}
}

func ifNode(then, els *skeleton.Node) *skeleton.Node {
	return &skeleton.Node{Kind: skeleton.NodeIf, CondKey: "if", Children: []*skeleton.Node{then, els}}
}

func skel(root *skeleton.Node) *skeleton.DecisionSkeleton {
	return &skeleton.DecisionSkeleton{Workflow: "wf", Root: root}
}

func kinds(ds []versiongate.Delta) []versiongate.DeltaKind {
	out := make([]versiongate.DeltaKind, len(ds))
	for i := range ds {
		out[i] = ds[i].Kind
	}
	return out
}

func TestDiff(t *testing.T) {
	cases := []struct {
		name string
		old  *skeleton.Node
		new  *skeleton.Node
		want []versiongate.DeltaKind
	}{
		{"identical", seq(act("A"), act("B")), seq(act("A"), act("B")), nil},
		{"add", seq(act("A")), seq(act("A"), act("B")), []versiongate.DeltaKind{versiongate.DeltaAdded}},
		{"remove", seq(act("A"), act("B")), seq(act("A")), []versiongate.DeltaKind{versiongate.DeltaRemoved}},
		{"reorder", seq(act("A"), act("B")), seq(act("B"), act("A")), []versiongate.DeltaKind{versiongate.DeltaReordered}},
		{"retype", seq(act("A")), seq(act("B")), []versiongate.DeltaKind{versiongate.DeltaRetyped}},
		{"option-change", seq(timer("5s")), seq(timer("10s")), []versiongate.DeltaKind{versiongate.DeltaOptionChange}},
		{"new-wrapper", seq(act("A")), seq(act("A"), ifNode(seq(act("B")), seq())), []versiongate.DeltaKind{versiongate.DeltaNewWrapper}},
		{"gated-add", seq(act("A")), seq(act("A"), gate("g", seq(), seq(act("B")))), []versiongate.DeltaKind{versiongate.DeltaAdded}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := versiongate.Diff(skel(c.old), skel(c.new))
			gotKinds := kinds(got)
			if len(gotKinds) != len(c.want) {
				t.Fatalf("got %v deltas, want %v\n%+v", gotKinds, c.want, got)
			}
			for i := range c.want {
				if gotKinds[i] != c.want[i] {
					t.Errorf("delta %d = %v, want %v", i, gotKinds[i], c.want[i])
				}
			}
		})
	}
}

// TestDiff_GatedAddCarriesGate verifies the added decision inside a new gate
// carries the gate's changeID (the classifier uses this to return PASS).
func TestDiff_GatedAddCarriesGate(t *testing.T) {
	old := skel(seq(act("A")))
	new := skel(seq(act("A"), gate("new-change", seq(), seq(act("B")))))
	got := versiongate.Diff(old, new)
	if len(got) != 1 {
		t.Fatalf("want 1 delta, got %d: %+v", len(got), got)
	}
	if got[0].EnclosingGate == nil || got[0].EnclosingGate.ChangeID != "new-change" {
		t.Errorf("delta EnclosingGate = %+v, want changeID new-change", got[0].EnclosingGate)
	}
}

// TestDiff_ReorderNotAddRemove is the key precision assertion: a swap is one
// reorder, not an add plus a remove.
func TestDiff_ReorderNotAddRemove(t *testing.T) {
	got := versiongate.Diff(skel(seq(act("A"), act("B"))), skel(seq(act("B"), act("A"))))
	if len(got) != 1 || got[0].Kind != versiongate.DeltaReordered {
		t.Fatalf("want single reorder, got %+v", got)
	}
}
