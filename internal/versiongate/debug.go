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
	"sort"
	"strings"

	"github.com/cadence-workflow/go-static-analysis/internal/domain"
	"github.com/cadence-workflow/go-static-analysis/internal/skeleton"
)

// DebugDump mirrors Diagnose's setup EXACTLY — the same seed detection, skeleton
// extraction, cross-revision matching, and Diff — but instead of classifying
// deltas into findings it renders, for every matched entry workflow (optionally
// filtered by a substring of the workflow's qualified name), the OLD and NEW
// decision-skeleton trees and the raw deltas between them.
//
// It exists to answer one question when the analyzer emits no finding on a change
// we believe is unsafe: is that a real analysis result (trees were built, the two
// revisions were compared, and the diff genuinely found nothing) or a
// loading/plumbing gap (the seed was never matched, the tree is empty, a helper
// wasn't inlined, or a target collapsed to anonymous)? The rendered trees make
// the difference visible.
func DebugDump(oldSrcs, newSrcs []domain.Source, opts Options, filter string) (string, error) {
	oldRes, oldDeclInfo, err := indexRevision(oldSrcs)
	if err != nil {
		return "", fmt.Errorf("old revision: %w", err)
	}
	newRes, newDeclInfo, err := indexRevision(newSrcs)
	if err != nil {
		return "", fmt.Errorf("new revision: %w", err)
	}

	oldByKey := normalizeSkels(skeleton.Extract(oldRes, oldDeclInfo), opts.OldRoot)
	newByKey := normalizeSkels(skeleton.Extract(newRes, newDeclInfo), opts.NewRoot)
	newEntry := entrySeedFuncs(newRes, opts.NewRoot)

	var b strings.Builder
	fmt.Fprintf(&b, "old skeletons=%d  new skeletons=%d  new entry-seeds=%d\n",
		len(oldByKey), len(newByKey), len(newEntry))

	keys := make([]string, 0, len(newEntry))
	for k := range newEntry {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	shown := 0
	for _, k := range keys {
		if filter != "" && !strings.Contains(k, filter) {
			continue
		}
		shown++
		oldSk, inOld := oldByKey[k]
		newSk := newByKey[k]
		fmt.Fprintf(&b, "\n==== ENTRY WORKFLOW %s ====\n", k)
		fmt.Fprintf(&b, "matched-in-old=%v  new-skeleton=%v\n", inOld, newSk != nil)

		if newSk != nil {
			b.WriteString("--- NEW decision tree ---\n")
			renderNode(&b, newSk.Root, 1)
		}
		if oldSk != nil {
			b.WriteString("--- OLD decision tree ---\n")
			renderNode(&b, oldSk.Root, 1)
		}
		if inOld && newSk != nil {
			deltas := Diff(oldSk, newSk)
			fmt.Fprintf(&b, "--- DELTAS (%d) ---\n", len(deltas))
			for i := range deltas {
				dl := &deltas[i]
				fmt.Fprintf(&b, "  %-8s id=%q old=%q new=%q enclosingGate=%v\n",
					dl.Kind, dl.Identity, dl.OldSummary, dl.NewSummary, dl.EnclosingGate != nil)
			}
		}
	}
	if shown == 0 {
		b.WriteString("\n(no entry workflow matched the filter)\n")
	}
	return b.String(), nil
}

// renderNode prints one skeleton node and its subtree, indented by depth.
//
// It applies NO filtering of its own. What it prints is exactly the tree the
// differ walks, node for node — skeleton.Prune has already removed the
// decision-free control flow, and anything still present is something Diff
// aligns on.
//
// That identity is the point. This renderer previously hid decision-free nodes
// that Diff still compared, so two revisions could dump byte-identical trees
// while Diff reported deltas between them — leaving the one tool meant to
// explain a surprising result unable to show its cause. Do not reintroduce a
// filter here: the property "equal dumps imply zero deltas" is asserted by
// TestDumpEqualityImpliesNoDeltas and is what makes this dump trustworthy.
//
// The cost is verbosity. Decision-free seq/call/closure nodes now appear where
// they used to be elided. That is the honest picture.
func renderNode(b *strings.Builder, n *skeleton.Node, depth int) {
	if n == nil {
		return
	}
	ind := strings.Repeat("  ", depth)
	switch n.Kind {
	case skeleton.NodeDecision:
		d := n.Decision
		fmt.Fprintf(b, "%sDECISION %s target=%q dyn=%v opts=%v\n", ind, d.Op, d.Target, d.IsDynamic, d.Options)
	case skeleton.NodeCall:
		fmt.Fprintf(b, "%sCALL %s\n", ind, n.CallKey)
	case skeleton.NodeClosure:
		fmt.Fprintf(b, "%sCLOSURE %s\n", ind, n.CallKey)
	case skeleton.NodeGate:
		g := n.Gate
		fmt.Fprintf(b, "%sGATE change=%q min=%s max=%s\n", ind, g.ChangeID, g.MinSupported, g.MaxSupported)
	case skeleton.NodeIf:
		fmt.Fprintf(b, "%sIF\n", ind)
	case skeleton.NodeFor:
		fmt.Fprintf(b, "%sFOR\n", ind)
	case skeleton.NodeSwitch:
		fmt.Fprintf(b, "%sSWITCH\n", ind)
	case skeleton.NodeSelect:
		fmt.Fprintf(b, "%sSELECT\n", ind)
	case skeleton.NodeSeq:
		fmt.Fprintf(b, "%sSEQ\n", ind)
	default:
		fmt.Fprintf(b, "%s?kind=%d\n", ind, n.Kind)
	}
	for _, c := range n.Children {
		renderNode(b, c, depth+1)
	}
}
