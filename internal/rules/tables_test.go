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

package rules

import (
	"testing"

	"github.com/cadence-workflow/go-static-analysis/internal/suppress"
)

func TestForbiddenCallMeta_Table(t *testing.T) {
	cases := []struct {
		qn     string
		want   bool
		ruleID string
	}{
		{"time.Now", true, RuleTime},
		{"time.Sleep", true, RuleTime},
		{"time.NewTimer", true, RuleTime},
		{"math/rand.Intn", true, RuleRandom},
		{"crypto/rand.Read", true, RuleRandom},
		{"os.Getenv", true, RuleEnv},
		// Not forbidden: a method named Now on a user type, a deterministic helper.
		{"mypkg.Clock.Now", false, ""},
		{"fmt.Sprintf", false, ""},
		{"", false, ""},
	}
	for _, c := range cases {
		meta, ok := forbiddenCallMeta(c.qn, nil)
		if ok != c.want {
			t.Errorf("forbiddenCallMeta(%q) present=%v, want %v", c.qn, ok, c.want)
			continue
		}
		if ok && meta.RuleID != c.ruleID {
			t.Errorf("forbiddenCallMeta(%q) ruleID=%q, want %q", c.qn, meta.RuleID, c.ruleID)
		}
	}
}

func TestForbiddenCallMeta_Overrides(t *testing.T) {
	cfg := &suppress.Config{IdentOverrides: map[string]bool{
		"time.Now":              false, // suppress a table entry
		"acme/flipr.Client.Get": true,  // add a team-specific forbidden call
	}}

	if _, ok := forbiddenCallMeta("time.Now", cfg); ok {
		t.Error("override false should suppress time.Now")
	}
	meta, ok := forbiddenCallMeta("acme/flipr.Client.Get", cfg)
	if !ok {
		t.Fatal("override true should add acme/flipr.Client.Get")
	}
	if meta.RuleID != RuleConfig {
		t.Errorf("added override ruleID=%q, want %q", meta.RuleID, RuleConfig)
	}
	// A table entry with a true override keeps its own category.
	if meta, ok := forbiddenCallMeta("time.Sleep", &suppress.Config{
		IdentOverrides: map[string]bool{"time.Sleep": true},
	}); !ok || meta.RuleID != RuleTime {
		t.Errorf("time.Sleep with true override = (%v,%q), want (true,%q)", ok, meta.RuleID, RuleTime)
	}
}
