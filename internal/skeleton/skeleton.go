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

// Package skeleton extracts a workflow's normalized "decision skeleton": an
// ordered TREE of the decision-emitting operations it performs (spec §2), with
// helper skeletons inlined at their call sites (interprocedural). The tree
// preserves structured control flow so that a newly-added if/for/switch wrapper
// around decisions is detectable by a downstream diff.
//
// Positions (Node.Pos, DecisionSkeleton.Fset) belong to the revision the
// skeleton was extracted from and are used only for rendering — they are never
// compared across revisions. Cross-revision identity is carried by stable
// strings (cadenceids.QualifiedName, decision Op/Target/Options).
package skeleton

import (
	"go/token"

	"github.com/cadence-workflow/go-static-analysis/internal/cadenceids"
)

// NodeKind discriminates the node species in a decision skeleton.
type NodeKind int

const (
	// NodeSeq is an ordered block of children (a function/branch body).
	NodeSeq NodeKind = iota
	// NodeIf has children [thenSeq, elseSeq]; elseSeq is empty when absent.
	NodeIf
	// NodeFor is a loop with a single child seq (the body).
	NodeFor
	// NodeSwitch has one child seq per case, in source order.
	NodeSwitch
	// NodeSelect has one child seq per comm clause.
	NodeSelect
	// NodeGate is a GetVersion version gate; Gate is set and Children are the
	// branch seqs (for an if-gate: [defaultSeq, versionedSeq]).
	NodeGate
	// NodeDecision is a leaf: one decision-emitting op (Decision is set).
	NodeDecision
	// NodeCall is an inlined helper call site; CallKey is the helper's qualified
	// name and Children[0] is the helper's skeleton.
	NodeCall
	// NodeClosure is a func literal's body; CallKey is a stable, position-
	// independent name for the literal and Children[0] is its skeleton.
	//
	// The node sits at the literal's DEFINITION site, which in general is NOT
	// where it executes — a selector callback runs at Select(), a workflow.Go
	// body runs concurrently. So descending into closures recovers the decision
	// SET faithfully but not the decision ORDER, and the differ must not derive
	// ordering conclusions from a closure's position (see diff.go pairClosures).
	NodeClosure
)

// GateInfo carries the history-affecting attributes of a GetVersion gate.
type GateInfo struct {
	ChangeID     string
	MinSupported string
	MaxSupported string
}

// Node is one node in the decision-skeleton tree.
type Node struct {
	Kind     NodeKind
	Decision *cadenceids.Decision // NodeDecision
	Gate     *GateInfo            // NodeGate
	CallKey  string               // NodeCall: helper's qualified name; NodeClosure: the literal's key
	CondKey  string               // NodeIf/For/Switch/Select: structural key (not semantics)
	Children []*Node
	Pos      token.Pos // current-revision only; render-only, never compared cross-revision
}

// DecisionSkeleton is a workflow entry point's full (inlined) decision tree.
type DecisionSkeleton struct {
	Workflow string         // cadenceids.QualifiedName of the seed (cross-revision match key)
	RegName  string         // registered name if known (alternative match key)
	Root     *Node          // NodeSeq
	Fset     *token.FileSet // current revision, for rendering only
}
