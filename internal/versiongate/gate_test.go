// Copyright 2026 Uber Technologies, Inc.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package versiongate_test

import (
	"testing"

	"github.com/cadence-workflow/go-static-analysis/internal/finding"
	"github.com/cadence-workflow/go-static-analysis/internal/skeleton"
	"github.com/cadence-workflow/go-static-analysis/internal/versiongate"
)

// classifyOnly returns the non-Pass verdicts for a Diff of old vs new.
func classifyOnly(old, new *skeleton.DecisionSkeleton) []versiongate.Verdict {
	var out []versiongate.Verdict
	for _, d := range versiongate.Diff(old, new) {
		v := versiongate.Classify(d, old, new)
		if v.Kind != versiongate.VerdictPass {
			out = append(out, v)
		}
	}
	return out
}

func TestClassify_UngatedAddIsMissingGate(t *testing.T) {
	vs := classifyOnly(skel(seq(act("A"))), skel(seq(act("A"), act("B"))))
	if len(vs) != 1 || vs[0].Kind != versiongate.VerdictMissingGate || vs[0].Severity != finding.SeverityError {
		t.Fatalf("want one missing-gate error, got %+v", vs)
	}
}

func TestClassify_GatedAddIsPass(t *testing.T) {
	old := skel(seq(act("A")))
	new := skel(seq(act("A"), gate("new-g", seq(), seq(act("B")))))
	if vs := classifyOnly(old, new); len(vs) != 0 {
		t.Fatalf("gated add should be PASS (no findings), got %+v", vs)
	}
}

func TestClassify_ReusedChangeID(t *testing.T) {
	// Gate "g" already existed in OLD; NEW adds a decision inside its versioned branch.
	old := skel(seq(act("A"), gate("g", seq(), seq(act("B")))))
	new := skel(seq(act("A"), gate("g", seq(), seq(act("B"), act("C")))))
	vs := classifyOnly(old, new)
	if len(vs) != 1 || vs[0].Kind != versiongate.VerdictReusedChangeID || vs[0].ChangeID != "g" {
		t.Fatalf("want one reused-changeid for g, got %+v", vs)
	}
}

func TestClassify_MovedUnderNewGateIsPass(t *testing.T) {
	// B moves from top level into the new gate's default branch — safe.
	old := skel(seq(act("A"), act("B")))
	new := skel(seq(act("A"), gate("new-g", seq(act("B")), seq(act("B"), act("C")))))
	if vs := classifyOnly(old, new); len(vs) != 0 {
		t.Fatalf("wrapping B in a new gate should be PASS, got %+v", vs)
	}
}

func TestClassify_DynamicChangeIDIsWarning(t *testing.T) {
	old := skel(seq(act("A")))
	new := skel(seq(act("A"), gate("", seq(), seq(act("B"))))) // non-constant changeID
	vs := classifyOnly(old, new)
	if len(vs) != 1 || vs[0].Severity != finding.SeverityWarning {
		t.Fatalf("want one warning for dynamic changeID, got %+v", vs)
	}
}

func TestPrematureRemovals(t *testing.T) {
	old := skel(seq(act("A"), gate("g", seq(), seq(act("B")))))
	new := skel(seq(act("A")))
	got := versiongate.PrematureRemovals(old, new)
	if len(got) != 1 || got[0] != "g" {
		t.Fatalf("want [g], got %v", got)
	}
}
