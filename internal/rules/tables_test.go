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
