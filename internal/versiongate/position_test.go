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
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/cadence-workflow/go-static-analysis/internal/finding"
)

// This file guards one property: a bucket-2 finding never reports a line number
// that is wrong.
//
// It used to. makeFinding fell back to the seed workflow's own declaration
// position whenever a delta had no NEW-side position -- which is every pure
// removal, and every premature gate removal. The result was a finding pointing
// at the `func` line of the enclosing workflow: a real file, a real line, valid
// enough to survive every check, and describing something that was not there. On
// a production diff (D26300321) that sent a reader hunting through a 1000-line
// workflow for a removed Sleep that the analyzer had actually located 68 lines
// away, in the other revision.
//
// The rule now is: report the position of the thing being reported, tagged with
// the revision it lives in, or report no position at all.

// loc is a parsed "rev:file:line:col" finding location.
type loc struct {
	rev  string
	file string
	line int
}

// parseLoc splits a location from the RIGHT, because the file path contains
// colons on no platform we target but may contain anything else, and the tag is
// a fixed leading token.
func parseLoc(t *testing.T, s string) loc {
	t.Helper()
	parts := strings.Split(s, ":")
	if len(parts) < 4 {
		t.Fatalf("location %q is not rev:file:line:col", s)
	}
	line, err := strconv.Atoi(parts[len(parts)-2])
	if err != nil {
		t.Fatalf("location %q: bad line number: %v", s, err)
	}
	return loc{
		rev:  parts[0],
		file: strings.Join(parts[1:len(parts)-2], ":"),
		line: line,
	}
}

// sourceLine returns the 1-indexed line of a fixture file, for asserting that a
// finding points at the construct it describes rather than near it.
func sourceLine(t *testing.T, path string, line int) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	lines := strings.Split(string(b), "\n")
	if line < 1 || line > len(lines) {
		t.Fatalf("%s: line %d out of range (file has %d lines)", path, line, len(lines))
	}
	return strings.TrimSpace(lines[line-1])
}

// TestFindingLocation_AnchorsToTheReportedConstruct pins the exact position of
// findings whose site exists ONLY in the old revision -- the case the removed
// fallback used to mislocate. Both fixtures declare `func MyWorkflow` on line 9
// and hold the removed construct on line 11, so a regression to the seed-position
// fallback moves these to 9 and fails loudly.
func TestFindingLocation_AnchorsToTheReportedConstruct(t *testing.T) {
	tests := []struct {
		name       string
		fixture    string
		wantRev    string
		wantLine   int
		wantSrcHas string
		wantMsgHas string
	}{
		{
			name:       "removed activity points at the old call site",
			fixture:    "removeactivity",
			wantRev:    "old",
			wantLine:   11,
			wantSrcHas: "ExecuteActivity(ctx, ActB)",
			wantMsgHas: "removes decision",
		},
		{
			// The skeleton emits its gate node at the version BRANCH, not at the
			// GetVersion call that binds the variable (see extract.go: the call is
			// recorded as a gate binding and the node is created at the enclosing
			// if/switch). So the honest anchor is the `if v != DefaultVersion`
			// line -- the code that actually disappeared -- one line below the
			// GetVersion call. Asserted explicitly so a future change to where the
			// gate node is positioned has to be a deliberate decision.
			name:       "removed gate points at the old version branch",
			fixture:    "prematureremoval",
			wantRev:    "old",
			wantLine:   12,
			wantSrcHas: "if v != workflow.DefaultVersion",
			wantMsgHas: "was removed",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fs := diagnoseCase(t, tt.fixture)
			if len(fs) != 1 {
				t.Fatalf("want exactly 1 finding, got %d:%s", len(fs), renderAll(fs))
			}
			f := fs[0]
			if !strings.Contains(f.Message, tt.wantMsgHas) {
				t.Errorf("message = %q, want substring %q", f.Message, tt.wantMsgHas)
			}
			if f.Location == "" {
				t.Fatal("finding has no Location")
			}
			got := parseLoc(t, f.Location)
			if got.rev != tt.wantRev {
				t.Errorf("revision tag = %q, want %q (location %q)", got.rev, tt.wantRev, f.Location)
			}
			if got.line != tt.wantLine {
				t.Errorf("line = %d, want %d (location %q)", got.line, tt.wantLine, f.Location)
			}
			// The decisive check: the source at that position is the construct the
			// finding talks about, not merely a valid line in the same file.
			if src := sourceLine(t, got.file, got.line); !strings.Contains(src, tt.wantSrcHas) {
				t.Errorf("line %d of %s is %q, want it to contain %q",
					got.line, got.file, src, tt.wantSrcHas)
			}
		})
	}
}

// TestFindingLocation_NeverTheEnclosingFuncDecl is the corpus-wide form of the
// same rule, and needs no per-fixture expectations: whatever a finding points
// at, that source line must not be the `func` declaration of the workflow that
// contains it. No decision, gate, or wrapper is ever written on a func line, so
// landing there means the position was substituted rather than measured.
func TestFindingLocation_NeverTheEnclosingFuncDecl(t *testing.T) {
	for _, name := range corpusFixtures() {
		t.Run(name, func(t *testing.T) {
			for _, f := range diagnoseCase(t, name) {
				if f.Location == "" {
					continue // no position claimed: honest, and nothing to check
				}
				l := parseLoc(t, f.Location)
				if l.rev != "old" && l.rev != "new" {
					t.Errorf("location %q: revision tag %q is neither old nor new", f.Location, l.rev)
				}
				if src := sourceLine(t, l.file, l.line); strings.HasPrefix(src, "func ") {
					t.Errorf("finding %q points at a func declaration (%s -> %q); "+
						"the seed-position fallback appears to have returned",
						f.Message, f.Location, src)
				}
			}
		})
	}
}

// TestFindingLocation_EveryFindingIsLocatable is a completeness check on the
// corpus rather than on the code: it documents that every violation these
// fixtures produce CAN be located, so a future empty Location is a real
// regression and not a fixture that was always unlocatable. The production
// contract is weaker on purpose -- an unlocatable finding renders without a
// position rather than inventing one.
func TestFindingLocation_EveryFindingIsLocatable(t *testing.T) {
	for _, name := range corpusFixtures() {
		t.Run(name, func(t *testing.T) {
			for _, f := range diagnoseCase(t, name) {
				if f.Location == "" {
					t.Errorf("finding %q has no location; expected every corpus finding to be locatable", f.Message)
				}
			}
		})
	}
}

// TestRenderedOutputCarriesTheRevisionTag checks the tag survives Render, which
// is what CI actually prints. Render is given the NEW FileSet only, so an
// old-side finding would silently lose its position -- or worse, resolve against
// the wrong FileSet -- if the pre-rendered Location were not preferred.
func TestRenderedOutputCarriesTheRevisionTag(t *testing.T) {
	fs := diagnoseCase(t, "removeactivity")
	if len(fs) != 1 {
		t.Fatalf("want 1 finding, got %d", len(fs))
	}
	// A nil FileSet proves the point: nothing here may depend on resolving a
	// position at render time.
	out := fs[0].Render(nil)
	if !strings.Contains(out, "(old:") {
		t.Errorf("rendered output lacks an old-revision tag:\n%s", out)
	}
	if strings.Contains(out, "new:") {
		t.Errorf("rendered output claims a new-revision position for a pure removal:\n%s", out)
	}
	var _ finding.Finding = fs[0]
}
