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
	"fmt"
	"go/token"
	"go/types"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/cadence-workflow/go-static-analysis/internal/domain"
	"github.com/cadence-workflow/go-static-analysis/internal/finding"
	"github.com/cadence-workflow/go-static-analysis/internal/skeleton"
)

// RuleID is the Bucket 2 finding identifier (mirrors Bucket 1's CADENCE_* ids).
const RuleID = "CADENCE_VERSION_GATE"

// Options configures a differential run.
type Options struct {
	// Changed scopes analysis to workflows whose seed file base name is in this
	// set (git diff --name-only). Empty analyzes everything.
	Changed []string
	// OldRoot/NewRoot are import-path prefixes stripped from qualified names when
	// matching workflows across revisions. In real git use both revisions share
	// the module path, so the default ("") already matches; they exist so paired
	// testdata trees (…/old, …/new) with differing import paths still match.
	OldRoot string
	NewRoot string
}

// Timings records how long each phase of a differential run took, so a caller
// can see where the wall-clock goes: Index is building the per-revision domain
// (call graph + seeds) from the already-type-checked sources; Extract is turning
// that into the two decision-skeleton trees; Diff is aligning the trees and
// classifying each delta. All exclude source LOADING (parse + type-check), which
// happens before Diagnose is ever called.
type Timings struct {
	Index   time.Duration // domain.Compute for both revisions
	Extract time.Duration // skeleton.Extract + normalize + entry-seed selection
	Diff    time.Duration // per-workflow Diff + gate classification
}

// Diagnose is the framework-agnostic differential core. Given the OLD
// (merge-base) and NEW (head) revisions as independent []domain.Source, it
// extracts each revision's decision skeletons, matches workflow ENTRY points by
// (normalized) qualified name, diffs them, and classifies each delta against the
// version-gate rules. Helpers are diffed only as inlined into their callers.
func Diagnose(oldSrcs, newSrcs []domain.Source, opts Options) ([]finding.Finding, error) {
	findings, _, err := DiagnoseTimed(oldSrcs, newSrcs, opts)
	return findings, err
}

// DiagnoseTimed is Diagnose with per-phase wall-clock timings (see Timings). The
// findings and error it returns are identical to Diagnose; the timings exist for
// profiling the analyzer against real corpora.
func DiagnoseTimed(oldSrcs, newSrcs []domain.Source, opts Options) ([]finding.Finding, Timings, error) {
	var t Timings

	t0 := time.Now()
	oldRes, oldDeclInfo, err := indexRevision(oldSrcs)
	if err != nil {
		return nil, t, fmt.Errorf("old revision: %w", err)
	}
	newRes, newDeclInfo, err := indexRevision(newSrcs)
	if err != nil {
		return nil, t, fmt.Errorf("new revision: %w", err)
	}
	t.Index = time.Since(t0)

	t0 = time.Now()
	oldByKey := normalizeSkels(skeleton.Extract(oldRes, oldDeclInfo), opts.OldRoot)
	newByKey := normalizeSkels(skeleton.Extract(newRes, newDeclInfo), opts.NewRoot)
	newEntry := entrySeedFuncs(newRes, opts.NewRoot) // normalized key -> NEW entry seed fn
	t.Extract = time.Since(t0)

	t0 = time.Now()
	scope := map[string]bool{}
	for _, c := range opts.Changed {
		scope[filepath.Base(c)] = true
	}

	// Matched entry workflows (present in both revisions), deterministic order.
	var keys []string
	for k := range newEntry {
		if _, ok := oldByKey[k]; ok {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)

	// One FileSet per revision: positions are only meaningful against their own.
	oldFset, newFset := sourcesFset(oldSrcs), sourcesFset(newSrcs)

	var out []finding.Finding
	for _, k := range keys {
		oldSk, newSk := oldByKey[k], newByKey[k]
		if newSk == nil {
			continue
		}
		seedFn := newEntry[k]
		if len(scope) > 0 {
			if seedFn == nil || !scope[filepath.Base(seedFile(newRes, seedFn))] {
				continue
			}
		}
		gc := newGateCtx(oldSk, newSk)
		for _, d := range Diff(oldSk, newSk) {
			v := gc.classify(d)
			if v.Kind == VerdictPass {
				continue
			}
			out = append(out, makeFinding(seedFn, d, v, oldFset, newFset))
		}
		for _, rg := range gc.prematureRemovals() {
			out = append(out, prematureFinding(seedFn, rg, oldFset))
		}
	}
	t.Diff = time.Since(t0)
	return out, t, nil
}

// Render formats findings for CLI/CI output using the NEW revision's FileSet.
func Render(fs []finding.Finding, fset *token.FileSet) string {
	var b strings.Builder
	for i := range fs {
		b.WriteString(fs[i].Render(fset))
	}
	return b.String()
}

func seedFile(res *domain.Result, fn *types.Func) string {
	n := res.Nodes[fn]
	if n == nil || n.Decl == nil {
		return ""
	}
	return res.Fset.Position(n.Decl.Pos()).Filename
}

// posLabel renders pos against the FileSet of the revision that OWNS it, tagged
// with which revision that is, e.g. "new:workflow/workflow.go:835:3".
//
// The tag is not decoration. A bucket-2 finding can be anchored in either
// revision, and the two do not share line numbering: a change earlier in the
// file shifts everything below it, so "835" alone sends a reader to the wrong
// line roughly whenever the diff is non-trivial. The tag says which checkout the
// number is for.
//
// Returns "" for an absent or invalid position. Callers must render nothing in
// that case rather than substituting an approximation.
func posLabel(rev string, pos token.Pos, fset *token.FileSet) string {
	if fset == nil || pos == token.NoPos {
		return ""
	}
	p := fset.Position(pos)
	if !p.IsValid() {
		return ""
	}
	return rev + ":" + p.String()
}

// deltaLocation picks the one position a delta can be honestly anchored to,
// preferring the NEW revision (where the reader will be editing) and falling
// back to OLD for a pure removal, whose site exists nowhere else. A delta with
// neither -- possible when a node carries no position -- yields "", and the
// finding renders with no location.
//
// It never falls back to the enclosing workflow's declaration. That fallback is
// what previously stamped every removal with the `func` line of the workflow,
// producing a finding that pointed at real, valid, and entirely unrelated
// source. A location that is silently wrong is worse than none: it costs a
// reader the trip to the file before they learn it told them nothing.
func deltaLocation(d Delta, oldFset, newFset *token.FileSet) string {
	if loc := posLabel("new", d.NewPos, newFset); loc != "" {
		return loc
	}
	return posLabel("old", d.OldPos, oldFset)
}

func makeFinding(seedFn *types.Func, d Delta, v Verdict, oldFset, newFset *token.FileSet) finding.Finding {
	loc := deltaLocation(d, oldFset, newFset)
	// Target stays on the NEW side only. Render is handed the NEW FileSet, so
	// storing an OLD position here would resolve against the wrong FileSet; the
	// OLD anchor travels as the already-rendered loc instead.
	return finding.Finding{
		Workflow: seedFn,
		Target:   d.NewPos,
		Location: loc,
		RuleID:   RuleID,
		Severity: v.Severity,
		Message:  message(d, v),
		Chain: []finding.Reason{finding.ReasonSkeletonDelta{
			Kind:    d.Kind.String(),
			OldDesc: d.OldSummary,
			NewDesc: d.NewSummary,
			Site:    d.NewPos,
			Loc:     loc,
		}},
	}
}

// prematureFinding reports a GetVersion marker that OLD had and NEW does not. It
// is anchored to the gate's OLD position -- the removed gate exists in no other
// revision, so there is no NEW position to offer and none is invented.
func prematureFinding(seedFn *types.Func, rg removedGate, oldFset *token.FileSet) finding.Finding {
	loc := posLabel("old", rg.OldPos, oldFset)
	return finding.Finding{
		Workflow: seedFn,
		Target:   token.NoPos,
		Location: loc,
		RuleID:   RuleID,
		Severity: finding.SeverityError,
		Message: fmt.Sprintf("GetVersion gate %q was removed; keep it until all in-flight workflows that recorded "+
			"this marker have drained (static analysis cannot confirm they have)", rg.ChangeID),
		Chain: []finding.Reason{finding.ReasonSkeletonDelta{
			Kind:    VerdictPrematureRemoval.String(),
			OldDesc: "GetVersion(\"" + rg.ChangeID + "\")",
			Site:    token.NoPos,
			Loc:     loc,
		}},
	}
}

func message(d Delta, v Verdict) string {
	change := deltaPhrase(d)
	switch v.Kind {
	case VerdictReusedChangeID:
		return fmt.Sprintf("%s is gated by changeID %q, which already existed before this change; "+
			"use a new unique changeID in workflow.GetVersion", change, v.ChangeID)
	case VerdictMissingGate:
		if v.Severity == finding.SeverityWarning {
			return fmt.Sprintf("%s appears gated but its changeID is not a compile-time constant, "+
				"so the gate cannot be verified as new", change)
		}
		return fmt.Sprintf("%s without a new version gate; wrap the change behind "+
			"workflow.GetVersion(ctx, \"<changeID>\", workflow.DefaultVersion, 1) with the old "+
			"behavior in the DefaultVersion branch", change)
	default:
		return change
	}
}

func deltaPhrase(d Delta) string {
	switch d.Kind {
	case DeltaAdded:
		return "adds decision " + d.NewSummary
	case DeltaRemoved:
		return "removes decision " + d.OldSummary
	case DeltaReordered:
		return "reorders decision " + d.NewSummary
	case DeltaRetyped:
		return "changes decision " + d.OldSummary + " to " + d.NewSummary
	case DeltaOptionChange:
		return "changes options of " + d.OldSummary + " to " + d.NewSummary
	case DeltaNewWrapper:
		return "wraps decisions in a new " + d.NewSummary
	default:
		return "changes the decision skeleton"
	}
}
