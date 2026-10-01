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

package versiongate

import (
	"go/token"
	"sort"

	"github.com/cadence-workflow/go-static-analysis/internal/finding"
	"github.com/cadence-workflow/go-static-analysis/internal/skeleton"
)

// VerdictKind is the version-gate ruling for a skeleton delta (spec §4).
type VerdictKind int

const (
	// VerdictPass — the delta is safely accounted for (enclosed by a new gate,
	// or a decision merely moved under a new gate's default branch).
	VerdictPass VerdictKind = iota
	// VerdictMissingGate — a decision changed with no dominating new gate.
	VerdictMissingGate
	// VerdictReusedChangeID — the change is gated, but by a changeID that already
	// existed in OLD (reusing an old gate / changing an existing branch).
	VerdictReusedChangeID
	// VerdictPrematureRemoval — a GetVersion marker present in OLD is gone in NEW.
	VerdictPrematureRemoval
)

func (k VerdictKind) String() string {
	switch k {
	case VerdictPass:
		return "pass"
	case VerdictMissingGate:
		return "missing-gate"
	case VerdictReusedChangeID:
		return "reused-changeid"
	case VerdictPrematureRemoval:
		return "premature-removal"
	default:
		return "unknown"
	}
}

// Verdict is the classification of one delta (or one removed changeID).
type Verdict struct {
	Kind     VerdictKind
	ChangeID string
	Severity string // finding.SeverityError / finding.SeverityWarning; empty for Pass
	Note     string
}

// gateCtx precomputes the changeID sets and the identities gated by a NEW gate,
// so per-delta classification is O(1). Built once per matched workflow.
//
// oldIDs/newIDs map each changeID to the position of its gate in that revision,
// so a premature-removal finding can point at the gate that disappeared instead
// of guessing. Membership MUST be tested with the comma-ok form: token.NoPos is
// the zero value, so a gate with no recorded position is indistinguishable from
// an absent one by value alone.
type gateCtx struct {
	oldIDs        map[string]token.Pos
	newIDs        map[string]token.Pos
	newGatedIdent map[string]bool // decision identities enclosed by a changeID new in NEW
}

func newGateCtx(old, new *skeleton.DecisionSkeleton) gateCtx {
	oldIDs := changeIDs(old)
	newIDs := changeIDs(new)
	newOnly := map[string]bool{}
	for id := range newIDs {
		if _, inOld := oldIDs[id]; !inOld {
			newOnly[id] = true
		}
	}
	gi := map[string]bool{}
	collectGatedIdentities(new.Root, false, newOnly, gi)
	return gateCtx{oldIDs: oldIDs, newIDs: newIDs, newGatedIdent: gi}
}

// Classify applies the Tier-1 version-gate rule to a single delta. Tier 1 uses
// the delta's recorded enclosing gate (an approximation of true dominance); the
// ambiguous "gate present but changeID not a constant" case is a warning that
// Tier-2 CFG analysis would resolve.
func (g gateCtx) classify(d Delta) Verdict {
	if d.Kind == DeltaRemoved {
		// A removed decision that reappears under a NEW gate was moved into a
		// version branch (e.g. wrapped in the DefaultVersion branch) — safe.
		if d.Identity != "" && g.newGatedIdent[d.Identity] {
			return Verdict{Kind: VerdictPass}
		}
		// A decision removed together with its enclosing gate is reported once as
		// a premature gate removal, not again here.
		if d.EnclosingGate != nil {
			cid := d.EnclosingGate.ChangeID
			_, inOld := g.oldIDs[cid]
			_, inNew := g.newIDs[cid]
			if cid != "" && inOld && !inNew {
				return Verdict{Kind: VerdictPass}
			}
		}
		return Verdict{Kind: VerdictMissingGate, Severity: finding.SeverityError}
	}

	if d.EnclosingGate == nil {
		return Verdict{Kind: VerdictMissingGate, Severity: finding.SeverityError}
	}
	cid := d.EnclosingGate.ChangeID
	_, inOld := g.oldIDs[cid]
	_, inNew := g.newIDs[cid]
	switch {
	case cid == "":
		return Verdict{
			Kind:     VerdictMissingGate,
			Severity: finding.SeverityWarning,
			Note:     "gate present but its changeID is not a compile-time constant",
		}
	case inNew && !inOld:
		return Verdict{Kind: VerdictPass, ChangeID: cid}
	case inOld:
		return Verdict{Kind: VerdictReusedChangeID, ChangeID: cid, Severity: finding.SeverityError}
	default:
		return Verdict{Kind: VerdictPass, ChangeID: cid}
	}
}

// removedGate is a GetVersion marker that OLD had and NEW does not, carrying the
// position of the gate AS IT WAS IN OLD -- the only place it exists. That
// position belongs to the OLD revision's FileSet and must be resolved with it.
type removedGate struct {
	ChangeID string
	OldPos   token.Pos
}

// prematureRemovals returns the changeIDs present in OLD but gone in NEW, sorted
// by changeID, each with its OLD-revision gate position.
func (g gateCtx) prematureRemovals() []removedGate {
	var out []removedGate
	for id, pos := range g.oldIDs {
		if _, inNew := g.newIDs[id]; !inNew {
			out = append(out, removedGate{ChangeID: id, OldPos: pos})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ChangeID < out[j].ChangeID })
	return out
}

// Classify is the exported per-delta entry (recomputes context; for tests and
// external callers). Diagnose builds the context once instead.
func Classify(d Delta, old, new *skeleton.DecisionSkeleton) Verdict {
	return newGateCtx(old, new).classify(d)
}

// PrematureRemovals returns the changeIDs removed from OLD to NEW (spec §4).
func PrematureRemovals(old, new *skeleton.DecisionSkeleton) []string {
	rgs := newGateCtx(old, new).prematureRemovals()
	out := make([]string, 0, len(rgs))
	for _, rg := range rgs {
		out = append(out, rg.ChangeID)
	}
	return out
}

// changeIDs maps every GetVersion changeID in the skeleton to the position of
// its gate. A changeID gated at more than one site keeps the FIRST in pre-order
// walk, which is deterministic and is the earliest occurrence in the inlined
// tree -- an arbitrary but stable choice, since the finding is about the
// changeID rather than any one of its sites.
func changeIDs(s *skeleton.DecisionSkeleton) map[string]token.Pos {
	out := map[string]token.Pos{}
	var walk func(n *skeleton.Node)
	walk = func(n *skeleton.Node) {
		if n == nil {
			return
		}
		if n.Kind == skeleton.NodeGate && n.Gate != nil && n.Gate.ChangeID != "" {
			if _, seen := out[n.Gate.ChangeID]; !seen {
				out[n.Gate.ChangeID] = n.Pos
			}
		}
		for _, c := range n.Children {
			walk(c)
		}
	}
	if s != nil {
		walk(s.Root)
	}
	return out
}

// collectGatedIdentities records the identityKey of every decision enclosed by a
// gate whose changeID is in gateIDs (the new-only changeIDs).
func collectGatedIdentities(n *skeleton.Node, underGate bool, gateIDs, out map[string]bool) {
	if n == nil {
		return
	}
	if n.Kind == skeleton.NodeGate {
		ng := underGate || (n.Gate != nil && gateIDs[n.Gate.ChangeID])
		for _, c := range n.Children {
			collectGatedIdentities(c, ng, gateIDs, out)
		}
		return
	}
	if n.Kind == skeleton.NodeDecision {
		if underGate {
			out[identityKey(n)] = true
		}
		return
	}
	for _, c := range n.Children {
		collectGatedIdentities(c, underGate, gateIDs, out)
	}
}
