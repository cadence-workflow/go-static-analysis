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

package skeleton_test

import (
	"strings"
	"testing"

	"github.com/cadence-workflow/go-static-analysis/internal/cadenceids"
	"github.com/cadence-workflow/go-static-analysis/internal/skeleton"
)

// --- node fixtures -------------------------------------------------------------
//
// Builders rather than literals, so a case reads as the shape it is testing.
// Every builder returns *skeleton.Node, matching how the extractor produces them.

func fxDecision(op cadenceids.DecisionOp) *skeleton.Node {
	return &skeleton.Node{Kind: skeleton.NodeDecision, Decision: &cadenceids.Decision{Op: op}}
}

func fxGate(changeID string, children ...*skeleton.Node) *skeleton.Node {
	return &skeleton.Node{
		Kind:     skeleton.NodeGate,
		Gate:     &skeleton.GateInfo{ChangeID: changeID},
		Children: children,
	}
}

func fxNode(kind skeleton.NodeKind, children ...*skeleton.Node) *skeleton.Node {
	return &skeleton.Node{Kind: kind, Children: children}
}

func fxNamed(kind skeleton.NodeKind, key string, children ...*skeleton.Node) *skeleton.Node {
	return &skeleton.Node{Kind: kind, CallKey: key, Children: children}
}

// shape renders a tree to a compact one-line form so a case can state its
// expectation as a readable string instead of a nested literal.
func shape(n *skeleton.Node) string {
	if n == nil {
		return "<nil>"
	}
	var b strings.Builder
	var walk func(*skeleton.Node)
	walk = func(x *skeleton.Node) {
		switch x.Kind {
		case skeleton.NodeDecision:
			b.WriteString("D")
		case skeleton.NodeGate:
			b.WriteString("G")
		case skeleton.NodeCall:
			b.WriteString("C")
		case skeleton.NodeClosure:
			b.WriteString("FL")
		case skeleton.NodeIf:
			b.WriteString("IF")
		case skeleton.NodeFor:
			b.WriteString("FOR")
		case skeleton.NodeSwitch:
			b.WriteString("SW")
		case skeleton.NodeSelect:
			b.WriteString("SEL")
		default:
			b.WriteString("SEQ")
		}
		if len(x.Children) == 0 {
			return
		}
		b.WriteString("(")
		for i, c := range x.Children {
			if i > 0 {
				b.WriteString(",")
			}
			walk(c)
		}
		b.WriteString(")")
	}
	walk(n)
	return b.String()
}

// TestPrune covers both outcomes of the prune predicate for every node kind:
// control-flow nodes are dropped when their subtree carries no decision and no
// gate, and kept otherwise; named and sequence nodes are never dropped.
func TestPrune(t *testing.T) {
	tests := []struct {
		name string
		in   *skeleton.Node
		want string
	}{
		{
			name: "decision-free if is dropped",
			in:   fxNode(skeleton.NodeSeq, fxDecision(cadenceids.OpSleep), fxNode(skeleton.NodeIf, fxNode(skeleton.NodeSeq))),
			want: "SEQ(D)",
		},
		{
			name: "if holding a decision is kept",
			in:   fxNode(skeleton.NodeSeq, fxNode(skeleton.NodeIf, fxNode(skeleton.NodeSeq, fxDecision(cadenceids.OpSleep)))),
			want: "SEQ(IF(SEQ(D)))",
		},
		{
			name: "gate with empty arms is kept",
			in:   fxNode(skeleton.NodeSeq, fxGate("change-1", fxNode(skeleton.NodeSeq), fxNode(skeleton.NodeSeq))),
			want: "SEQ(G(SEQ,SEQ))",
		},
		{
			name: "if holding only a gate is kept",
			in:   fxNode(skeleton.NodeSeq, fxNode(skeleton.NodeIf, fxNode(skeleton.NodeSeq, fxGate("change-1")))),
			want: "SEQ(IF(SEQ(G)))",
		},
		{
			name: "decision-free for is dropped",
			in:   fxNode(skeleton.NodeSeq, fxNode(skeleton.NodeFor, fxNode(skeleton.NodeSeq))),
			want: "SEQ",
		},
		{
			name: "decision-free switch is dropped",
			in:   fxNode(skeleton.NodeSeq, fxNode(skeleton.NodeSwitch, fxNode(skeleton.NodeSeq))),
			want: "SEQ",
		},
		{
			name: "decision-free select is dropped",
			in:   fxNode(skeleton.NodeSeq, fxNode(skeleton.NodeSelect, fxNode(skeleton.NodeSeq))),
			want: "SEQ",
		},
		{
			name: "outer if kept because a nested if holds a decision",
			in: fxNode(skeleton.NodeSeq,
				fxNode(skeleton.NodeIf, fxNode(skeleton.NodeSeq,
					fxNode(skeleton.NodeIf, fxNode(skeleton.NodeSeq, fxDecision(cadenceids.OpActivity)))))),
			want: "SEQ(IF(SEQ(IF(SEQ(D)))))",
		},
		{
			name: "decision-free branch pruned from an otherwise live if",
			in: fxNode(skeleton.NodeSeq,
				fxNode(skeleton.NodeIf,
					fxNode(skeleton.NodeSeq, fxDecision(cadenceids.OpActivity)),
					fxNode(skeleton.NodeSeq, fxNode(skeleton.NodeIf, fxNode(skeleton.NodeSeq))))),
			want: "SEQ(IF(SEQ(D),SEQ))",
		},
		{
			name: "decision-free call is kept: its key is a unique alignment anchor",
			in:   fxNode(skeleton.NodeSeq, fxNamed(skeleton.NodeCall, "pkg.helper", fxNode(skeleton.NodeSeq))),
			want: "SEQ(C(SEQ))",
		},
		{
			name: "decision-free closure is kept for the same reason",
			in:   fxNamed(skeleton.NodeClosure, "handleEvent", fxNode(skeleton.NodeSeq)),
			want: "FL(SEQ)",
		},
		{
			name: "decision-free seq is kept",
			in:   fxNode(skeleton.NodeSeq, fxNode(skeleton.NodeSeq)),
			want: "SEQ(SEQ)",
		},
		{
			name: "decision-free if nested inside a kept call is still dropped",
			in: fxNamed(skeleton.NodeCall, "pkg.helper",
				fxNode(skeleton.NodeSeq, fxNode(skeleton.NodeIf, fxNode(skeleton.NodeSeq)), fxDecision(cadenceids.OpSleep))),
			want: "C(SEQ(D))",
		},
		{
			name: "node with no children is unchanged",
			in:   fxNode(skeleton.NodeSeq),
			want: "SEQ",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := shape(skeleton.Prune(tt.in)); got != tt.want {
				t.Errorf("Prune() = %s, want %s", got, tt.want)
			}
		})
	}
}

// TestPruneNil is the nil guard, kept out of the table because the table's
// shape() comparison is about structure rather than nil handling.
func TestPruneNil(t *testing.T) {
	if got := skeleton.Prune(nil); got != nil {
		t.Errorf("Prune(nil) = %v, want nil", got)
	}
}
