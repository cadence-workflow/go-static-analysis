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

package finding

import (
	"go/token"
	"regexp"
	"strings"
	"testing"
)

func TestReasonDescribe(t *testing.T) {
	tests := []struct {
		name string
		r    Reason
		want string
	}{
		{"go", ReasonConcurrency{Kind: ConcurrencyGo}, "starts a goroutine"},
		{"send", ReasonConcurrency{Kind: ConcurrencySend}, "sends on a native channel"},
		{"recv", ReasonConcurrency{Kind: ConcurrencyRecv}, "receives from a native channel"},
		{"chanrange", ReasonConcurrency{Kind: ConcurrencyRange}, "ranges over a native channel"},
		{"maprange", ReasonMapRange{}, "ranges over a map"},
		{"nilcall", ReasonFuncCall{}, "calls a non-deterministic function"},
		{"nilvar", ReasonVarAccess{}, "accesses a non-deterministic variable"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.r.Describe(); !strings.Contains(got, tt.want) {
				t.Errorf("Describe() = %q, want substring %q", got, tt.want)
			}
		})
	}
}

func TestFindingRender(t *testing.T) {
	fset := token.NewFileSet()
	f := &Finding{
		Message: "non-deterministic time read",
		RuleID:  "NDW001",
		Chain: []Reason{
			ReasonFuncCall{},
			ReasonMapRange{},
		},
	}
	out := f.Render(fset)
	// Header carries rule id + message; nil workflow renders as "workflow".
	for _, want := range []string{"[NDW001]", "workflow:", "non-deterministic time read", "calls", "ranges over a map"} {
		if !strings.Contains(out, want) {
			t.Errorf("Render() missing %q; got:\n%s", want, out)
		}
	}
	// The chain should be indented (two-space per depth).
	if !strings.Contains(out, "\n  calls") {
		t.Errorf("Render() first chain line not indented; got:\n%s", out)
	}
	if !strings.Contains(out, "\n    ranges over a map") {
		t.Errorf("Render() second chain line not indented two levels; got:\n%s", out)
	}
}

// --- location rendering ------------------------------------------------------
//
// Bucket 2 compares two revisions loaded by two independent packages.Load calls
// and therefore holds two FileSets, while Render is handed only one. A position
// from the other revision resolved against it yields a confidently wrong
// file:line, so bucket 2 renders its own locations and passes them through
// Finding.Location / the Located interface. Bucket 1 sets neither and must keep
// its exact historical output -- the shadow job parses it.

// posIn builds a valid token.Pos in a synthetic file, so Render has something
// real to resolve without touching the filesystem.
func posIn(fset *token.FileSet, name string, size, offset int) token.Pos {
	return fset.AddFile(name, -1, size).Pos(offset)
}

// bucket1LocRe is the location pattern the shadow job's dt_filter_to_added greps
// for when restricting bucket-1 findings to lines the PR touched
// (experimental/scripts/lib_difftime.sh). A finding line it cannot match is
// dropped from CI output entirely, so this shape is load-bearing, not cosmetic.
var bucket1LocRe = regexp.MustCompile(`\([^()]+:[0-9]+:[0-9]+\)$`)

// TestRenderBucket1FormatUnchanged is the regression guard for that filter. Every
// line of a bucket-1-shaped finding -- header and chain alike -- must still end
// in a bare "(file:line:col)", with no revision tag and no other decoration.
func TestRenderBucket1FormatUnchanged(t *testing.T) {
	fset := token.NewFileSet()
	f := &Finding{
		Message: "non-deterministic time read",
		RuleID:  "NDW001",
		Target:  posIn(fset, "/repo/pkg/a.go", 200, 10),
		Chain: []Reason{
			ReasonFuncCall{Site: posIn(fset, "/repo/pkg/b.go", 200, 20)},
			ReasonMapRange{Site: posIn(fset, "/repo/pkg/c.go", 200, 30)},
		},
	}
	for _, line := range strings.Split(strings.TrimRight(f.Render(fset), "\n"), "\n") {
		if !bucket1LocRe.MatchString(line) {
			t.Errorf("line %q does not match the shadow job's location regex %s", line, bucket1LocRe)
		}
		if strings.Contains(line, "new:") || strings.Contains(line, "old:") {
			t.Errorf("line %q carries a revision tag; bucket 1 output must be untagged", line)
		}
	}
}

func TestRenderLocationOverridesFileSet(t *testing.T) {
	fset := token.NewFileSet()
	// Target resolves to a real position, but Location must win: this models an
	// old-revision finding whose Target belongs to a FileSet Render never sees.
	tests := []struct {
		name       string
		f          Finding
		wantHas    string
		wantAbsent string
	}{
		{
			name: "finding location beats target",
			f: Finding{
				Message:  "m",
				Target:   posIn(fset, "/repo/wrong.go", 200, 10),
				Location: "old:/repo/right.go:11:2",
			},
			wantHas:    "(old:/repo/right.go:11:2)",
			wantAbsent: "wrong.go",
		},
		{
			name: "reason location beats reason pos",
			f: Finding{
				Message: "m",
				Chain: []Reason{ReasonSkeletonDelta{
					Kind: "removed",
					Loc:  "old:/repo/right.go:11:2",
					Site: posIn(fset, "/repo/wrong.go", 200, 10),
				}},
			},
			wantHas:    "(old:/repo/right.go:11:2)",
			wantAbsent: "wrong.go",
		},
		{
			name: "no location and no valid pos renders nothing",
			f: Finding{
				Message: "m",
				Chain:   []Reason{ReasonSkeletonDelta{Kind: "removed"}},
			},
			wantHas:    "m",
			wantAbsent: "(",
		},
		{
			name: "reason without a location falls back to its pos",
			f: Finding{
				Message: "m",
				Chain:   []Reason{ReasonSkeletonDelta{Kind: "removed", Site: posIn(fset, "/repo/fb.go", 200, 10)}},
			},
			wantHas:    "/repo/fb.go:1:11",
			wantAbsent: "old:",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.f.Render(fset)
			if !strings.Contains(got, tt.wantHas) {
				t.Errorf("Render() = %q, want substring %q", got, tt.wantHas)
			}
			if strings.Contains(got, tt.wantAbsent) {
				t.Errorf("Render() = %q, want it NOT to contain %q", got, tt.wantAbsent)
			}
		})
	}
}

// TestRenderNilFileSetIsSafe covers the path bucket 2 relies on: when every
// location is pre-rendered, Render must not need a FileSet at all.
func TestRenderNilFileSetIsSafe(t *testing.T) {
	f := &Finding{
		Message:  "m",
		Location: "old:/repo/a.go:11:2",
		Chain:    []Reason{ReasonSkeletonDelta{Kind: "removed", Loc: "old:/repo/a.go:11:2"}},
	}
	got := f.Render(nil)
	if strings.Count(got, "(old:/repo/a.go:11:2)") != 2 {
		t.Errorf("Render(nil) = %q, want the pre-rendered location on both lines", got)
	}
}
