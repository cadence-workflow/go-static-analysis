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

package skeleton

import "slices"

// Pruning drops control-flow nodes that cannot affect a workflow's decision
// sequence.
//
// WHY. Cadence's replay check compares the decisions the code produces against
// the decisions recorded in history, in order, one at a time
// (internal/workflow_replayer_utils.go: matchReplayWithHistory). Control flow
// is not recorded. So an `if`, `for`, `switch` or `select` that contains no
// decision and no version gate contributes nothing to what replay can observe:
// removing it cannot change the decision sequence this package models, nor the
// relative order of the decisions that remain.
//
// WHY IT MATTERS. Every control-flow node of a kind shares one alignment key —
// fullKey renders them all as the bare "IF", "FOR", "SW", "SEL" — so to the
// cross-revision differ they are interchangeable tokens. A revision that adds a
// decision-free `if err != nil { return err }` therefore perturbs the alignment
// of the *meaningful* control flow around it, and a wrapper that fails to pair
// is reported as a removal of everything inside it plus an unrelated insertion.
// Both halves are phantoms: nothing was added or removed. Named nodes do not
// have this problem (a call keys as "C|<qualified name>", a closure as
// "FL|<name>"), which is why only control flow is pruned here.
//
// The rest of the pipeline already treats decision-free control flow as
// meaningless — the differ refuses to report it (versiongate: addedSubtree
// guards on hasDecision) and the debug renderer hid it from tree dumps. Pruning
// is the same policy applied one step earlier, in the one place that was
// missed: alignment.
//
// LIMITATION. An early `return` inside a decision-free `if` does affect whether
// later decisions execute. Pruning discards that, but the skeleton has never
// modelled reachability or `return` in the first place, so nothing previously
// tracked is lost — the gap is pre-existing and this only makes it explicit.

// Prune returns n with every decision-free control-flow node removed from its
// subtree. Nodes are dropped whole rather than having their children reparented:
// by the predicate such a subtree holds nothing history-affecting, so there is
// nothing to lift out.
//
// Gates always survive, even with empty arms. A GetVersion marker with no
// decisions under it still registers its changeID, and premature-removal
// detection compares the changeID sets of the two revisions (versiongate:
// changeIDs, prematureRemovals) — dropping such a gate would silently turn a
// removed marker into a clean result.
//
// Prune is applied by Extract to each entry workflow's tree. ExtractDecl is
// deliberately left unpruned: it is the raw intraprocedural building block.
func Prune(n *Node) *Node {
	if n == nil {
		return nil
	}
	var kept []*Node
	for _, c := range n.Children {
		if isControlFlow(c) && !carriesHistory(c) {
			continue
		}
		kept = append(kept, Prune(c))
	}
	n.Children = kept
	return n
}

// isControlFlow reports whether n is a pure control-flow node — one whose
// alignment key carries no identity of its own and therefore collides with
// every other node of the same kind.
func isControlFlow(n *Node) bool {
	switch n.Kind {
	case NodeIf, NodeFor, NodeSwitch, NodeSelect:
		return true
	}
	return false
}

// carriesHistory reports whether n or any descendant is something Cadence
// replay can observe: a decision, or a version gate whose changeID takes part
// in cross-revision comparison.
func carriesHistory(n *Node) bool {
	if n == nil {
		return false
	}
	switch n.Kind {
	case NodeDecision, NodeGate:
		return true
	}
	return slices.ContainsFunc(n.Children, carriesHistory)
}
