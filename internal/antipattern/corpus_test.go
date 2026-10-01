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

package antipattern_test

import (
	"testing"

	"github.com/cadence-workflow/go-static-analysis/internal/antipattern"
	"github.com/cadence-workflow/go-static-analysis/internal/domain"
	"github.com/cadence-workflow/go-static-analysis/internal/finding"
	"github.com/cadence-workflow/go-static-analysis/internal/loader"
)

// loadCases loads the given testdata cases in one go/packages invocation,
// indexed by import path. The single load keeps the test within its timeout: the
// shared Cadence stub and stdlib are type-checked once, not once per case.
func loadCases(t *testing.T, dirs ...string) map[string]domain.Source {
	t.Helper()
	pkgs, err := loader.LoadGOPATH("../../testdata", dirs...)
	if err != nil {
		t.Fatalf("load corpus: %v", err)
	}
	byPath := make(map[string]domain.Source, len(pkgs))
	for _, src := range loader.Sources(pkgs) {
		byPath[src.Pkg.Path()] = src
	}
	return byPath
}

// diagnose runs Bucket 1 analysis over one already-loaded case, counted per RuleID.
func diagnose(t *testing.T, corpus map[string]domain.Source, dir string) (map[string]int, []finding.Finding) {
	t.Helper()
	src, ok := corpus[dir]
	if !ok {
		t.Fatalf("case %q not present in loaded corpus", dir)
	}
	fs, err := antipattern.Diagnose([]domain.Source{src}, nil)
	if err != nil {
		t.Fatalf("diagnose %s: %v", dir, err)
	}
	m := map[string]int{}
	for i := range fs {
		m[fs[i].RuleID]++
	}
	return m, fs
}

func TestAntipattern_Corpus(t *testing.T) {
	cases := []struct {
		name string
		dir  string
		want map[string]int // RuleID -> exact count; empty means no findings
	}{
		{"time direct+onehop", "cases/timecase", map[string]int{"CADENCE_TIME": 2}},
		{"time twohop", "cases/twohop", map[string]int{"CADENCE_TIME": 1}},
		{"randomness", "cases/randcase", map[string]int{"CADENCE_RANDOM": 2}},
		{"os env/io", "cases/osenv", map[string]int{"CADENCE_ENV": 2}},
		{"concurrency", "cases/concurrency", map[string]int{"CADENCE_CONCURRENCY": 7}},
		{"map range", "cases/maprange", map[string]int{"CADENCE_MAP_ITERATION": 1}},
		{"go closure", "cases/goclosure", map[string]int{"CADENCE_CONCURRENCY": 1, "CADENCE_TIME": 1}},
		{"sideeffect exempt", "cases/sideeffect", map[string]int{"CADENCE_TIME": 1}},
		{"ignore directive", "cases/ignorecase", map[string]int{"CADENCE_TIME": 1}},
		{"safe (traps)", "cases/safe", map[string]int{}},
	}

	// One load for the whole corpus; each case is analyzed from the shared packages.
	dirs := make([]string, len(cases))
	for i := range cases {
		dirs[i] = cases[i].dir
	}
	corpus := loadCases(t, dirs...)

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, all := diagnose(t, corpus, c.dir)
			// every expected rule matches its exact count
			for rule, n := range c.want {
				if got[rule] != n {
					t.Errorf("%s: rule %s count = %d, want %d\nall findings: %s", c.dir, rule, got[rule], n, renderAll(all))
				}
			}
			// no unexpected rules
			for rule, n := range got {
				if _, ok := c.want[rule]; !ok {
					t.Errorf("%s: unexpected rule %s (count %d)\nall findings: %s", c.dir, rule, n, renderAll(all))
				}
			}
		})
	}
}

// TestAntipattern_MapRangeSeverity asserts the map-range finding is a warning,
// not an error (spec §4.4 / §8).
func TestAntipattern_MapRangeSeverity(t *testing.T) {
	corpus := loadCases(t, "cases/maprange")
	_, fs := diagnose(t, corpus, "cases/maprange")
	if len(fs) != 1 {
		t.Fatalf("want 1 finding, got %d", len(fs))
	}
	if fs[0].Sev() != finding.SeverityWarning {
		t.Errorf("map range severity = %q, want %q", fs[0].Sev(), finding.SeverityWarning)
	}
}

func renderAll(fs []finding.Finding) string {
	out := ""
	for i := range fs {
		out += "\n  " + fs[i].RuleID + " sev=" + fs[i].Sev() + " :: " + fs[i].Message
	}
	if out == "" {
		return "(none)"
	}
	return out
}
