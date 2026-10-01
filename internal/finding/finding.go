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

// Package finding defines the shared result type both analyzer buckets emit:
// a Finding is a non-determinism problem traced back to a workflow entry point,
// with an ordered call/reason chain explaining how the workflow reaches it.
//
// This package is a leaf: it depends only on the standard library (go/token,
// go/types) so that both the go/analysis-based bucket 1 and the standalone
// bucket 2 binary can produce the identical output shape.
package finding

import (
	"fmt"
	"go/token"
	"go/types"
	"strings"
)

// Reason is one link in the explanation of why a workflow is non-deterministic:
// e.g. "calls helper f", "f ranges over a map", "f calls time.Now".
type Reason interface {
	// Describe renders a single human-readable line (no position).
	Describe() string
	// Pos is the source position the reason anchors to.
	Pos() token.Pos
}

// Located is an OPTIONAL interface a Reason may implement to supply its own
// already-rendered location string, used verbatim in place of resolving Pos
// against the FileSet passed to Render.
//
// It exists for the differential bucket, which compares two revisions loaded by
// two independent packages.Load calls and therefore holds TWO FileSets. A
// position from the OLD revision is meaningless in the NEW revision's FileSet:
// resolving it there yields a confidently wrong file:line. Such a reason renders
// its location itself, against the FileSet that actually owns the position, and
// returns the result here.
//
// A Reason that does not implement Located, or returns "", is rendered the old
// way. That keeps every existing reason type — and so all of bucket 1's output —
// byte-for-byte unchanged.
type Located interface {
	// Location returns a pre-rendered location, or "" to fall back to Pos.
	Location() string
}

// Finding is a single non-determinism problem attributed to a workflow.
type Finding struct {
	// Workflow is the seed workflow function the problem traces back to.
	// May be nil for findings not tied to a specific workflow.
	Workflow *types.Func
	// Target is the offending source position (the leaf of the chain).
	Target token.Pos
	// Chain is ordered from the workflow outward to the offending site:
	// workflow -> helper -> ... -> offending call/construct.
	Chain []Reason
	// Message is a one-line summary of the problem.
	Message string
	// RuleID identifies the rule that produced the finding (set by bucket rules).
	RuleID string
	// Severity is "error" or "warning". Empty is treated as "error".
	Severity string
	// Location, when non-empty, is used verbatim as the finding's location
	// instead of resolving Target against Render's FileSet — the Finding-level
	// counterpart of the Located interface, for the same two-FileSet reason.
	//
	// A finding that cannot be honestly localized leaves BOTH this and Target
	// empty and renders with no location at all. That is deliberate: a missing
	// location is a smaller lie than a plausible-looking wrong one.
	Location string
}

// Severity levels for a Finding.
const (
	SeverityError   = "error"
	SeverityWarning = "warning"
)

// Sev returns the finding's severity, defaulting to SeverityError when unset.
func (f *Finding) Sev() string {
	if f.Severity == "" {
		return SeverityError
	}
	return f.Severity
}

// Render produces a hierarchical, indented call-chain string for CLI/CI output.
func (f *Finding) Render(fset *token.FileSet) string {
	var b strings.Builder
	wf := "workflow"
	if f.Workflow != nil {
		wf = f.Workflow.FullName()
	}
	if sev := f.Sev(); sev != SeverityError {
		fmt.Fprintf(&b, "[%s] ", sev)
	}
	if f.RuleID != "" {
		fmt.Fprintf(&b, "[%s] ", f.RuleID)
	}
	fmt.Fprintf(&b, "%s: %s", wf, f.Message)
	if loc := renderLoc(f.Location, f.Target, fset); loc != "" {
		fmt.Fprintf(&b, " (%s)", loc)
	}
	b.WriteByte('\n')

	for i, r := range f.Chain {
		indent := strings.Repeat("  ", i+1)
		pre := ""
		if l, ok := r.(Located); ok {
			pre = l.Location()
		}
		loc := ""
		if s := renderLoc(pre, r.Pos(), fset); s != "" {
			loc = " (" + s + ")"
		}
		fmt.Fprintf(&b, "%s%s%s\n", indent, r.Describe(), loc)
	}
	return b.String()
}

// renderLoc picks a location to print: a pre-rendered one wins, otherwise pos is
// resolved against fset. Returns "" when neither is usable, which callers render
// as no location rather than as a placeholder.
func renderLoc(pre string, pos token.Pos, fset *token.FileSet) string {
	if pre != "" {
		return pre
	}
	if fset == nil {
		return ""
	}
	if p := fset.Position(pos); p.IsValid() {
		return p.String()
	}
	return ""
}
