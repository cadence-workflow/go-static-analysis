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
	"sync"
	"testing"

	"github.com/cadence-workflow/go-static-analysis/internal/finding"
	"github.com/cadence-workflow/go-static-analysis/internal/loader"
	"github.com/cadence-workflow/go-static-analysis/internal/versiongate"
)

const casePrefix = "cases/"

// Loading a fixture pair costs two full packages.Load calls (~1s each), and
// several tests now assert different properties over the SAME fixture set. The
// results are immutable, so they are computed once per fixture and shared;
// without this the suite exceeds its 60s budget purely on redundant type
// checking. Guarded by a mutex so adding t.Parallel() later stays safe.
var (
	diagnoseMu    sync.Mutex
	diagnoseCache = map[string][]finding.Finding{}
)

// diagnoseCase loads a paired old/new fixture tree and runs the differential
// core, memoized per fixture name. Callers must treat the result as read-only.
func diagnoseCase(t *testing.T, name string) []finding.Finding {
	t.Helper()
	diagnoseMu.Lock()
	defer diagnoseMu.Unlock()
	if fs, ok := diagnoseCache[name]; ok {
		return fs
	}
	fs := loadAndDiagnose(t, name)
	diagnoseCache[name] = fs
	return fs
}

func loadAndDiagnose(t *testing.T, name string) []finding.Finding {
	t.Helper()
	base := "cases/versiongate/" + name
	oldPkgs, err := loader.LoadGOPATH("../../testdata", base+"/old")
	if err != nil {
		t.Fatalf("load old %s: %v", name, err)
	}
	newPkgs, err := loader.LoadGOPATH("../../testdata", base+"/new")
	if err != nil {
		t.Fatalf("load new %s: %v", name, err)
	}
	fs, err := versiongate.Diagnose(
		loader.Sources(oldPkgs), loader.Sources(newPkgs),
		versiongate.Options{
			OldRoot: casePrefix + "versiongate/" + name + "/old",
			NewRoot: casePrefix + "versiongate/" + name + "/new",
		},
	)
	if err != nil {
		t.Fatalf("diagnose %s: %v", name, err)
	}
	return fs
}

// corpusCase is one paired fixture under testdata/src/cases/versiongate and the
// finding counts it must produce.
type corpusCase struct {
	name     string
	wantErr  int
	wantWarn int
}

// corpusCases is package-level so tests other than the count check can iterate
// the same fixture set (see corpusFixtures) instead of keeping a second list
// that silently falls out of date when a fixture is added.
var corpusCases = []corpusCase{
	// Ungated violations (spec-008 superset).
	{"addactivity", 1, 0},
	{"reorder", 1, 0},
	{"retype", 1, 0},
	{"timerchange", 1, 0},
	{"addhelper", 1, 0}, // interprocedural — spec-008 misses this
	{"removeactivity", 1, 0},
	// Version-gate specifics.
	{"reusedchangeid", 1, 0},
	{"prematureremoval", 1, 0},
	// A `||` guard is not a gate: an in-flight execution can still reach the new
	// decision, so this must stay an error.
	{"ungatedor", 1, 0},
	// Decisions inside a func literal are part of the skeleton: the extractor
	// descends into closures, so an ungated addition there is still an error.
	{"closureadd", 1, 0},
	// Safe / carve-outs (zero findings).
	{"gatedadd", 0, 0},
	{"gatedaddhelper", 0, 0},
	{"gatednested", 0, 0},   // gate var bound in an enclosing block
	{"gatedcompound", 0, 0}, // version comparison as one `&&` conjunct
	{"closuregated", 0, 0},  // the closureadd change, gated inside the closure
	// The func literal passed to workflow.SideEffect is the marker payload,
	// not a decision sequence, so it stays exempt from closure descent.
	{"closuresideeffect", 0, 0},
	{"brandnew", 0, 0},
	{"inputargchange", 0, 0},
	{"nondecision", 0, 0},
	// A decision-free `if` added ahead of two existing guarded blocks. It
	// emits nothing to Cadence history, so it must not perturb alignment.
	// Before skeleton.Prune this pair reported phantom deltas: the activity's
	// guard paired with the new empty guard, so its contents read as removed.
	{"emptyifnoise", 0, 0},
}

// corpusFixtures is just the names, for tests that assert a property over every
// fixture rather than a per-fixture expectation.
func corpusFixtures() []string {
	out := make([]string, 0, len(corpusCases))
	for _, c := range corpusCases {
		out = append(out, c.name)
	}
	return out
}

func TestVersionGate_Corpus(t *testing.T) {
	for _, c := range corpusCases {
		t.Run(c.name, func(t *testing.T) {
			fs := diagnoseCase(t, c.name)
			var errs, warns int
			for i := range fs {
				if fs[i].Sev() == finding.SeverityError {
					errs++
				} else {
					warns++
				}
			}
			if errs != c.wantErr || warns != c.wantWarn {
				t.Fatalf("%s: got %d error / %d warning, want %d / %d\n%s",
					c.name, errs, warns, c.wantErr, c.wantWarn, renderAll(fs))
			}
		})
	}
}

func renderAll(fs []finding.Finding) string {
	out := ""
	for i := range fs {
		out += "\n  [" + fs[i].Sev() + "] " + fs[i].RuleID + " :: " + fs[i].Message
	}
	if out == "" {
		return "  (no findings)"
	}
	return out
}
