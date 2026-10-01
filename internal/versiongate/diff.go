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

// Package versiongate is the framework-agnostic differential core of Bucket 2.
// It diffs two decision skeletons (merge-base OLD vs head NEW), classifies each
// delta against the version-gate rules, and emits findings. It operates on two
// already-loaded revisions (two []domain.Source) with no git dependency, so it
// is unit-testable on paired fixtures.
package versiongate

import (
	"go/token"
	"sort"
	"strings"

	"github.com/cadence-workflow/go-static-analysis/internal/skeleton"
)

// DeltaKind classifies how a workflow's decision skeleton changed across revisions.
type DeltaKind int

const (
	DeltaAdded        DeltaKind = iota // a new decision site appeared
	DeltaRemoved                       // a decision site was removed
	DeltaReordered                     // a decision site's relative order changed
	DeltaRetyped                       // a slot now schedules a different activity/op
	DeltaOptionChange                  // a history-affecting option changed (e.g. timer duration)
	DeltaNewWrapper                    // a new if/for/switch/select wraps decision sites
)

func (k DeltaKind) String() string {
	switch k {
	case DeltaAdded:
		return "added"
	case DeltaRemoved:
		return "removed"
	case DeltaReordered:
		return "reordered"
	case DeltaRetyped:
		return "retyped"
	case DeltaOptionChange:
		return "option-change"
	case DeltaNewWrapper:
		return "new-wrapper"
	default:
		return "unknown"
	}
}

// Delta is one difference between the OLD and NEW decision skeletons of a matched
// workflow. EnclosingGate is the innermost GetVersion gate dominating the changed
// site in the relevant skeleton (nil if none); the classifier uses it to decide
// PASS.
//
// NewPos and OldPos anchor the delta in the NEW and OLD revision respectively,
// and each is token.NoPos when that side has no node: a pure addition has no
// OldPos, a pure removal no NewPos. They MUST NOT be interchanged. The two
// revisions are loaded by separate packages.Load calls and so have separate
// FileSets; resolving OldPos against the NEW FileSet produces a valid-looking
// position pointing at unrelated code. Callers resolve each against the FileSet
// of its own revision.
type Delta struct {
	Kind          DeltaKind
	Workflow      string
	NewPos        token.Pos
	OldPos        token.Pos
	Identity      string // decision identity (Op+Target); "" for wrappers. Lets a removal be recognized as a move under a new gate.
	OldSummary    string
	NewSummary    string
	EnclosingGate *skeleton.GateInfo
}

// Diff compares two decision skeletons for the same workflow and returns the
// ordered list of deltas (empty if the decision skeletons are equivalent).
//
// The comparison is a recursive, order-sensitive tree diff:
//
//  1. seq aligns the children of two sequence nodes with an LCS over fullKey, so
//     unchanged decisions stay paired even when others are inserted around them.
//  2. recursePair descends into each matched pair: gates align their arms, calls
//     and closures descend into their body, control-flow nodes align children
//     pairwise, and two identical decisions produce nothing.
//  3. Children left unmatched on either side go to reconcile, which tries
//     progressively weaker pairings before giving up: same closure (recurse, no
//     delta), same fullKey elsewhere in the seq (reordered), same identity with
//     different options (option-change), same slot with a different target
//     (retyped).
//  4. Whatever is still unmatched is a real addition or removal, expanded by
//     addedSubtree / removedSubtree.
//
// Structural nodes (if/for/switch/select) are compared but never reported on
// their own account. Their CondKey is a shape marker, never the condition's
// semantics, so rewriting a condition is invisible while the shape is not. A
// matched one emits nothing. An unmatched one on the NEW side is reported only
// when it contains a decision, as a single DeltaNewWrapper subsuming its
// children: a new wrapper around existing decisions changes whether or how often
// they run on replay, which is a hazard even though no decision was added. One
// containing no decisions is dropped, since Cadence history cannot see it.
// Removals are transparent — removedSubtree recurses through wrappers and
// reports only the decisions lost.
func Diff(old, new *skeleton.DecisionSkeleton) []Delta {
	d := &differ{workflow: new.Workflow}
	d.seq(old.Root, new.Root, nil, nil)
	return d.deltas
}

type differ struct {
	workflow string
	deltas   []Delta
}

// seq aligns the children of two NodeSeq nodes and records deltas. oldGate/newGate
// carry the innermost enclosing GetVersion gate in each revision.
func (d *differ) seq(oldSeq, newSeq *skeleton.Node, oldGate, newGate *skeleton.GateInfo) {
	oldCh := children(oldSeq)
	newCh := children(newSeq)

	pairs := lcs(oldCh, newCh)
	matchedOld := make(map[int]bool, len(pairs))
	matchedNew := make(map[int]bool, len(pairs))
	for _, p := range pairs {
		matchedOld[p[0]] = true
		matchedNew[p[1]] = true
		d.recursePair(oldCh[p[0]], newCh[p[1]], oldGate, newGate)
	}

	var uo, un []*skeleton.Node
	for i, n := range oldCh {
		if !matchedOld[i] {
			uo = append(uo, n)
		}
	}
	for i, n := range newCh {
		if !matchedNew[i] {
			un = append(un, n)
		}
	}
	d.reconcile(uo, un, oldGate, newGate)
}

// recursePair descends into a pair of nodes matched (equal fullKey) by the LCS.
func (d *differ) recursePair(a, b *skeleton.Node, oldGate, newGate *skeleton.GateInfo) {
	switch a.Kind {
	case skeleton.NodeGate:
		// Same changeID gate existed in both revisions; changes inside its
		// branches are gated by an OLD gate (the changeID already existed).
		d.alignChildren(a, b, a.Gate, b.Gate)
	case skeleton.NodeCall, skeleton.NodeClosure:
		d.seq(child0(a), child0(b), oldGate, newGate)
	case skeleton.NodeIf, skeleton.NodeFor, skeleton.NodeSwitch, skeleton.NodeSelect, skeleton.NodeSeq:
		d.alignChildren(a, b, oldGate, newGate)
	case skeleton.NodeDecision:
		// identical fullKey -> no change
	}
}

// alignChildren pairwise-diffs the child seqs of two matched container nodes.
func (d *differ) alignChildren(a, b *skeleton.Node, oldGate, newGate *skeleton.GateInfo) {
	ac, bc := a.Children, b.Children
	n := min(len(ac), len(bc))
	for i := 0; i < n; i++ {
		d.seq(ac[i], bc[i], oldGate, newGate)
	}
	for i := n; i < len(bc); i++ {
		d.addedSubtree(bc[i], newGate)
	}
	for i := n; i < len(ac); i++ {
		d.removedSubtree(ac[i], oldGate)
	}
}

// reconcile classifies the unmatched OLD (uo) and NEW (un) children into
// reorder / option-change / retype / added / removed deltas.
func (d *differ) reconcile(uo, un []*skeleton.Node, oldGate, newGate *skeleton.GateInfo) {
	uo, un = d.pairClosures(uo, un, oldGate, newGate)
	uo, un = d.pairReorder(uo, un, newGate)
	uo, un = d.pairOptionChange(uo, un, newGate)
	uo, un = d.pairRetype(uo, un, newGate)
	for _, n := range un {
		d.addedSubtree(n, newGate)
	}
	for _, n := range uo {
		d.removedSubtree(n, oldGate)
	}
}

// pairClosures matches unmatched closures with an identical fullKey on both
// sides and recurses into them WITHOUT emitting a delta for the move itself.
//
// A closure node sits at its definition site, not where it executes, so a
// closure that shifted position carries no ordering information worth
// reporting — unlike a decision or a helper call, which is why NodeClosure is
// deliberately absent from reorderable().
//
// This pass exists because doing nothing is worse than either alternative: an
// unpaired closure falls through pairReorder (not reorderable) and pairRetype
// (not a decision) into addedSubtree AND removedSubtree, which reports every
// decision inside it as both added and removed. Pairing here suppresses that
// while still surfacing genuine changes nested inside, via d.seq.
//
// Known limitation: a RENAMED closure changes fullKey, so it matches nothing
// here and its contents do come back as add + remove. Noisy but not silent,
// and a rename can legitimately be a rewrite.
func (d *differ) pairClosures(uo, un []*skeleton.Node, oldGate, newGate *skeleton.GateInfo) ([]*skeleton.Node, []*skeleton.Node) {
	usedOld := make([]bool, len(uo))
	var leftNew []*skeleton.Node
	for _, nn := range un {
		if nn.Kind != skeleton.NodeClosure {
			leftNew = append(leftNew, nn)
			continue
		}
		mi := -1
		for i, on := range uo {
			if !usedOld[i] && on.Kind == skeleton.NodeClosure && fullKey(on) == fullKey(nn) {
				mi = i
				break
			}
		}
		if mi >= 0 {
			usedOld[mi] = true
			d.seq(child0(uo[mi]), child0(nn), oldGate, newGate)
		} else {
			leftNew = append(leftNew, nn)
		}
	}
	return leftovers(uo, usedOld), leftNew
}

// pairReorder matches unmatched decision/call nodes with an identical fullKey on
// both sides — the node is present in both revisions but moved.
func (d *differ) pairReorder(uo, un []*skeleton.Node, newGate *skeleton.GateInfo) ([]*skeleton.Node, []*skeleton.Node) {
	usedOld := make([]bool, len(uo))
	var leftNew []*skeleton.Node
	for _, nn := range un {
		if !reorderable(nn) {
			leftNew = append(leftNew, nn)
			continue
		}
		mi := -1
		for i, on := range uo {
			if !usedOld[i] && reorderable(on) && fullKey(on) == fullKey(nn) {
				mi = i
				break
			}
		}
		if mi >= 0 {
			usedOld[mi] = true
			d.emit(DeltaReordered, uo[mi], nn, newGate, describeNode(nn), describeNode(nn))
		} else {
			leftNew = append(leftNew, nn)
		}
	}
	return leftovers(uo, usedOld), leftNew
}

// pairOptionChange matches unmatched decisions with the same identity (Op+Target)
// but differing options (e.g. a timer whose duration changed).
func (d *differ) pairOptionChange(uo, un []*skeleton.Node, newGate *skeleton.GateInfo) ([]*skeleton.Node, []*skeleton.Node) {
	usedOld := make([]bool, len(uo))
	var leftNew []*skeleton.Node
	for _, nn := range un {
		if nn.Kind != skeleton.NodeDecision {
			leftNew = append(leftNew, nn)
			continue
		}
		mi := -1
		for i, on := range uo {
			if !usedOld[i] && on.Kind == skeleton.NodeDecision && identityKey(on) == identityKey(nn) {
				mi = i
				break
			}
		}
		if mi >= 0 {
			usedOld[mi] = true
			d.emit(DeltaOptionChange, uo[mi], nn, newGate, describeNode(uo[mi]), describeNode(nn))
		} else {
			leftNew = append(leftNew, nn)
		}
	}
	return leftovers(uo, usedOld), leftNew
}

// pairRetype pairs leftover decisions positionally: a slot that changed which
// activity/op it schedules.
func (d *differ) pairRetype(uo, un []*skeleton.Node, newGate *skeleton.GateInfo) ([]*skeleton.Node, []*skeleton.Node) {
	uoD, uoO := partitionDecisions(uo)
	unD, unO := partitionDecisions(un)
	k := min(len(uoD), len(unD))
	for i := 0; i < k; i++ {
		d.emit(DeltaRetyped, uoD[i], unD[i], newGate, describeNode(uoD[i]), describeNode(unD[i]))
	}
	leftOld := append(uoO, uoD[k:]...)
	leftNew := append(unO, unD[k:]...)
	return leftOld, leftNew
}

// addedSubtree enumerates the decision-affecting changes in a NEW subtree that
// has no OLD counterpart. A new control-flow wrapper containing decisions is
// reported as one DeltaNewWrapper (subsuming its children); a new gate updates
// the enclosing-gate context so decisions inside it classify as PASS.
func (d *differ) addedSubtree(n *skeleton.Node, newGate *skeleton.GateInfo) {
	switch n.Kind {
	case skeleton.NodeDecision:
		d.emit(DeltaAdded, nil, n, newGate, "", describeNode(n))
	case skeleton.NodeGate:
		for _, c := range n.Children {
			d.addedSubtree(c, n.Gate)
		}
	case skeleton.NodeIf, skeleton.NodeFor, skeleton.NodeSwitch, skeleton.NodeSelect:
		if !hasDecision(n) {
			return
		}
		// A wrapper whose decisions ALL sit behind a gate inside it is not a
		// hazard in its own right: an in-flight execution takes the default arm
		// and emits nothing new, so the gate already accounts for the change.
		// Descend instead of reporting the wrapper, so each decision is judged
		// against the gate that actually encloses it — a new changeID passes, a
		// reused one is still caught as VerdictReusedChangeID.
		//
		// This also keeps skeleton pruning honest. Pruning is content-dependent
		// and therefore asymmetric: a block that is decision-free in OLD (pruned)
		// but gate-carrying in NEW (kept) loses the pairing that used to let the
		// differ descend into it, and the NEW block then arrives here looking
		// brand new. Reporting it as an ungated wrapper would be a false alarm —
		// see the gatednested corpus fixture.
		if gatedDecisionsOnly(n) {
			for _, c := range n.Children {
				d.addedSubtree(c, newGate)
			}
			return
		}
		d.emit(DeltaNewWrapper, nil, n, newGate, "", describeNode(n))
	case skeleton.NodeCall, skeleton.NodeSeq, skeleton.NodeClosure:
		// Transparent: recurse rather than emitting one opaque DeltaNewWrapper.
		// A per-decision DeltaAdded carries a real line number inside the closure
		// and a populated Delta.Identity, which the "moved under a new gate"
		// escape hatch in gate.go relies on.
		for _, c := range n.Children {
			d.addedSubtree(c, newGate)
		}
	}
}

// removedSubtree enumerates the decisions removed with an OLD subtree.
func (d *differ) removedSubtree(n *skeleton.Node, oldGate *skeleton.GateInfo) {
	switch n.Kind {
	case skeleton.NodeDecision:
		d.emit(DeltaRemoved, n, nil, oldGate, describeNode(n), "")
	case skeleton.NodeGate:
		for _, c := range n.Children {
			d.removedSubtree(c, n.Gate)
		}
	default:
		for _, c := range n.Children {
			d.removedSubtree(c, oldGate)
		}
	}
}

// emit records one delta. oldNode/newNode are the nodes on each side, either of
// which may be nil for a one-sided change; each contributes only the position of
// its own revision, so no position is ever attributed to the wrong FileSet.
func (d *differ) emit(kind DeltaKind, oldNode, newNode *skeleton.Node, gate *skeleton.GateInfo, oldSum, newSum string) {
	newPos, oldPos := token.NoPos, token.NoPos
	if newNode != nil {
		newPos = newNode.Pos
	}
	if oldNode != nil {
		oldPos = oldNode.Pos
	}
	// Identity is revision-independent (Op+Target), so either side answers; the
	// NEW node is preferred purely so a two-sided delta reads from the new code.
	id := ""
	for _, n := range []*skeleton.Node{newNode, oldNode} {
		if n != nil && n.Kind == skeleton.NodeDecision {
			id = identityKey(n)
			break
		}
	}
	d.deltas = append(d.deltas, Delta{
		Kind:          kind,
		Workflow:      d.workflow,
		NewPos:        newPos,
		OldPos:        oldPos,
		Identity:      id,
		OldSummary:    oldSum,
		NewSummary:    newSum,
		EnclosingGate: gate,
	})
}

// --- keys, alignment, and helpers --------------------------------------------

func reorderable(n *skeleton.Node) bool {
	return n.Kind == skeleton.NodeDecision || n.Kind == skeleton.NodeCall
}

func partitionDecisions(ns []*skeleton.Node) (decisions, others []*skeleton.Node) {
	for _, n := range ns {
		if n.Kind == skeleton.NodeDecision {
			decisions = append(decisions, n)
		} else {
			others = append(others, n)
		}
	}
	return
}

func leftovers(ns []*skeleton.Node, used []bool) []*skeleton.Node {
	var out []*skeleton.Node
	for i, n := range ns {
		if !used[i] {
			out = append(out, n)
		}
	}
	return out
}

func hasDecision(n *skeleton.Node) bool {
	if n == nil {
		return false
	}
	if n.Kind == skeleton.NodeDecision {
		return true
	}
	for _, c := range n.Children {
		if hasDecision(c) {
			return true
		}
	}
	return false
}

// gatedDecisionsOnly reports whether every decision in n's subtree sits under a
// gate at or below n. Vacuously true when n holds no decisions, so callers that
// care about that case must check hasDecision first.
//
// Callers pass control-flow nodes, so "at or below" is in practice "strictly
// below"; the distinction only matters if n itself is a gate, in which case the
// answer is trivially yes and no caller asks.
func gatedDecisionsOnly(n *skeleton.Node) bool {
	var walk func(x *skeleton.Node, underGate bool) bool
	walk = func(x *skeleton.Node, underGate bool) bool {
		if x == nil {
			return true
		}
		if x.Kind == skeleton.NodeDecision {
			return underGate
		}
		inner := underGate || x.Kind == skeleton.NodeGate
		for _, c := range x.Children {
			if !walk(c, inner) {
				return false
			}
		}
		return true
	}
	return walk(n, false)
}

func children(n *skeleton.Node) []*skeleton.Node {
	if n == nil {
		return nil
	}
	return n.Children
}

func child0(n *skeleton.Node) *skeleton.Node {
	if n == nil || len(n.Children) == 0 {
		return &skeleton.Node{Kind: skeleton.NodeSeq}
	}
	return n.Children[0]
}

// fullKey is the exact alignment token; identical fullKey means "same node" for
// LCS matching.
func fullKey(n *skeleton.Node) string {
	switch n.Kind {
	case skeleton.NodeDecision:
		dyn := ""
		if n.Decision.IsDynamic {
			dyn = "|dyn"
		}
		return "D|" + n.Decision.Op.String() + "|" + n.Decision.Target + "|" + optionsString(n.Decision.Options) + dyn
	case skeleton.NodeGate:
		return "G|" + n.Gate.ChangeID
	case skeleton.NodeCall:
		return "C|" + n.CallKey
	case skeleton.NodeClosure:
		// Must not fall through to the "SEQ" default: a closure aliased to a
		// sequence node would LCS-match any sibling seq. An anonymous closure
		// keys as the bare "FL|", making anonymous literals interchangeable and
		// aligning them positionally (same intent as SideEffect's empty target).
		return "FL|" + n.CallKey
	case skeleton.NodeIf:
		return "IF"
	case skeleton.NodeFor:
		return "FOR"
	case skeleton.NodeSwitch:
		return "SW"
	case skeleton.NodeSelect:
		return "SEL"
	default:
		return "SEQ"
	}
}

// identityKey ignores decision options, so a decision whose only change is an
// option value maps to the same identity across revisions.
func identityKey(n *skeleton.Node) string {
	if n.Kind == skeleton.NodeDecision {
		return "D|" + n.Decision.Op.String() + "|" + n.Decision.Target
	}
	return fullKey(n)
}

func optionsString(m map[string]string) string {
	if len(m) == 0 {
		return ""
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b strings.Builder
	for i, k := range keys {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(k)
		b.WriteByte('=')
		b.WriteString(m[k])
	}
	return b.String()
}

// lcs returns the index pairs of a longest common subsequence of a and b by
// fullKey, with deterministic tie-breaking.
func lcs(a, b []*skeleton.Node) [][2]int {
	n, m := len(a), len(b)
	if n == 0 || m == 0 {
		return nil
	}
	dp := make([][]int, n+1)
	for i := range dp {
		dp[i] = make([]int, m+1)
	}
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			if fullKey(a[i]) == fullKey(b[j]) {
				dp[i][j] = dp[i+1][j+1] + 1
			} else if dp[i+1][j] >= dp[i][j+1] {
				dp[i][j] = dp[i+1][j]
			} else {
				dp[i][j] = dp[i][j+1]
			}
		}
	}
	var pairs [][2]int
	i, j := 0, 0
	for i < n && j < m {
		if fullKey(a[i]) == fullKey(b[j]) {
			pairs = append(pairs, [2]int{i, j})
			i++
			j++
		} else if dp[i+1][j] >= dp[i][j+1] {
			i++
		} else {
			j++
		}
	}
	return pairs
}

func describeNode(n *skeleton.Node) string {
	switch n.Kind {
	case skeleton.NodeDecision:
		s := n.Decision.Op.String()
		if n.Decision.Target != "" {
			s += " " + shortName(n.Decision.Target)
		}
		if dur, ok := n.Decision.Options["duration"]; ok {
			s += " (" + dur + ")"
		}
		return s
	case skeleton.NodeGate:
		return "GetVersion(\"" + n.Gate.ChangeID + "\")"
	case skeleton.NodeIf:
		return "if-branch"
	case skeleton.NodeFor:
		return "loop"
	case skeleton.NodeSwitch:
		return "switch"
	case skeleton.NodeSelect:
		return "select"
	case skeleton.NodeCall:
		return "call " + shortName(n.CallKey)
	case skeleton.NodeClosure:
		if n.CallKey == "" {
			return "closure"
		}
		return "closure " + shortName(n.CallKey)
	default:
		return "block"
	}
}

func shortName(q string) string {
	if i := strings.LastIndex(q, "/"); i >= 0 {
		return q[i+1:]
	}
	return q
}
