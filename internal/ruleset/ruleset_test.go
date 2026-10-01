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
