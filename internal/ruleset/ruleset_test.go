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

package ruleset

import (
	"testing"

	"github.com/cadence-workflow/go-static-analysis/internal/finding"
)

type fakeRule struct {
	id       string
	findings []finding.Finding
}

func (r fakeRule) ID() string                          { return r.id }
func (r fakeRule) Check(RuleContext) []finding.Finding { return r.findings }

func TestRegistry(t *testing.T) {
	var reg Registry
	reg.Add(fakeRule{id: "A", findings: []finding.Finding{{RuleID: "A"}}})
	reg.Add(fakeRule{id: "B"})

	if got := len(reg.Rules()); got != 2 {
		t.Fatalf("want 2 rules, got %d", got)
	}
	out := reg.Run(RuleContext{})
	if len(out) != 1 || out[0].RuleID != "A" {
		t.Fatalf("want 1 finding from rule A, got %+v", out)
	}
}
