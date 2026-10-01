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
	"sort"
	"strings"

	"github.com/cadence-workflow/go-static-analysis/internal/domain"
	"github.com/cadence-workflow/go-static-analysis/internal/skeleton"
)

// ANSI helpers. color=false makes every wrapper a no-op, so the same rendering
// code produces plain text when piped or when the caller disables color.
const (
	ansiReset  = "\033[0m"
	ansiBold   = "\033[1m"
	ansiDim    = "\033[2m"
	ansiRed    = "\033[31m"
	ansiGreen  = "\033[32m"
	ansiYellow = "\033[33m"
	ansiCyan   = "\033[36m"
)

func paint(color bool, code, s string) string {
	if !color {
		return s
	}
	return code + s + ansiReset
}

// DiffView renders ONLY what changed between the two revisions, per matched entry
// workflow, in a compact colorized form — the eye-friendly alternative to dumping
// two full trees. Each change is a single line:
//
//	markers: + added (green)   - removed (red)   ~ retyped/reordered/option/wrapper (yellow)
//
// tagged UNGATED (red, will break in-flight replay) or gated (dim, safely behind
// a new GetVersion), and anchored to a file:line prefixed with the revision it
// belongs to -- "new:" for a site that exists in head, "old:" for one that only
// existed at the merge base (a removal, or a deleted gate). filter, if set,
// limits output to entry workflows whose qualified name contains the substring.
func DiffView(oldSrcs, newSrcs []domain.Source, opts Options, filter string, color bool) (string, error) {
	oldRes, oldDeclInfo, err := indexRevision(oldSrcs)
	if err != nil {
		return "", fmt.Errorf("old revision: %w", err)
	}
	newRes, newDeclInfo, err := indexRevision(newSrcs)
	if err != nil {
		return "", fmt.Errorf("new revision: %w", err)
	}
	// Each revision has its own FileSet; a position must be resolved against the
	// one that owns it or it silently names the wrong line. See posLabel.
	oldFset, newFset := sourcesFset(oldSrcs), sourcesFset(newSrcs)

	oldByKey := normalizeSkels(skeleton.Extract(oldRes, oldDeclInfo), opts.OldRoot)
	newByKey := normalizeSkels(skeleton.Extract(newRes, newDeclInfo), opts.NewRoot)
	newEntry := entrySeedFuncs(newRes, opts.NewRoot)

	keys := make([]string, 0, len(newEntry))
	for k := range newEntry {
		if _, ok := oldByKey[k]; ok {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)

	var b strings.Builder
	shown, totalChanges := 0, 0
	for _, k := range keys {
		if filter != "" && !strings.Contains(k, filter) {
			continue
		}
		oldSk, newSk := oldByKey[k], newByKey[k]
		if newSk == nil {
			continue
		}
		shown++

		gc := newGateCtx(oldSk, newSk)
		deltas := Diff(oldSk, newSk)
		premature := gc.prematureRemovals()

		name := strings.TrimPrefix(k, ".")
		file := ""
		if fn := newEntry[k]; fn != nil && newFset != nil {
			if p := newFset.Position(fn.Pos()); p.IsValid() {
				file = shortFile(p.Filename)
			}
		}
		fmt.Fprintf(&b, "\n%s  %s\n", paint(color, ansiBold, name), paint(color, ansiDim, file))

		if len(deltas) == 0 && len(premature) == 0 {
			fmt.Fprintf(&b, "  %s\n", paint(color, ansiDim, "(no decision changes)"))
			continue
		}
		for i := range deltas {
			d := &deltas[i]
			totalChanges++
			gated := gc.classify(*d).Kind == VerdictPass
			b.WriteString(renderDeltaLine(d, gated, oldFset, newFset, color))
		}
		for _, rg := range premature {
			totalChanges++
			fmt.Fprintf(&b, "  %s %s   %s   %s\n",
				paint(color, ansiRed+ansiBold, "!"),
				paint(color, ansiRed, "gate removed while still draining: "+rg.ChangeID),
				paint(color, ansiCyan, shortLabel("old", rg.OldPos, oldFset)),
				paint(color, ansiRed+ansiBold, "UNGATED"))
		}
	}
	if shown == 0 {
		b.WriteString("(no entry workflow matched)\n")
	}
	return b.String(), nil
}

// renderDeltaLine formats one delta as: "  <sym> <text>   rev:file:line   <tag>".
func renderDeltaLine(d *Delta, gated bool, oldFset, newFset *token.FileSet, color bool) string {
	var sym, code string
	switch d.Kind {
	case DeltaAdded:
		sym, code = "+", ansiGreen
	case DeltaRemoved:
		sym, code = "-", ansiRed
	default: // retyped / reordered / option-change / new-wrapper
		sym, code = "~", ansiYellow
	}

	text := d.NewSummary
	switch {
	case d.OldSummary != "" && d.NewSummary != "":
		text = d.OldSummary + " -> " + d.NewSummary
	case d.NewSummary == "":
		text = d.OldSummary
	}
	if d.Kind == DeltaReordered {
		text = "reordered: " + text
	}

	// NEW side preferred; a pure removal falls back to where it used to be. No
	// fallback beyond that: an unlocatable delta prints no location rather than
	// a misleading one.
	loc := shortLabel("new", d.NewPos, newFset)
	if loc == "" {
		loc = shortLabel("old", d.OldPos, oldFset)
	}

	tag := paint(color, ansiRed+ansiBold, "UNGATED")
	if gated {
		tag = paint(color, ansiDim, "gated")
	}
	return fmt.Sprintf("  %s %s   %s   %s\n",
		paint(color, code+ansiBold, sym),
		paint(color, code, text),
		paint(color, ansiCyan, loc),
		tag)
}

// shortLabel is posLabel in the narrow "rev:pkg/file:line" form this view uses
// (no column), resolving pos against the FileSet of the revision named by rev.
// Returns "" when there is no valid position to show.
func shortLabel(rev string, pos token.Pos, fset *token.FileSet) string {
	if fset == nil || pos == token.NoPos {
		return ""
	}
	p := fset.Position(pos)
	if !p.IsValid() {
		return ""
	}
	return fmt.Sprintf("%s:%s:%d", rev, shortFile(p.Filename), p.Line)
}

// shortFile trims a path to ".../<pkg>/<file>" so lines stay narrow.
func shortFile(path string) string {
	parts := strings.Split(path, "/")
	if len(parts) <= 2 {
		return path
	}
	return strings.Join(parts[len(parts)-2:], "/")
}

// sourcesFset returns the FileSet shared by one revision's sources. Call it per
// revision: the OLD and NEW slices come from separate packages.Load calls and
// carry different FileSets, and positions are not portable between them.
func sourcesFset(srcs []domain.Source) *token.FileSet {
	for _, s := range srcs {
		if s.Fset != nil {
			return s.Fset
		}
	}
	return nil
}
