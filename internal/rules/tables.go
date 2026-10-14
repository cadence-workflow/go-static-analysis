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

// Package rules implements the Bucket 1 antipattern detection rules on top of the
// shared core. Each Rule inspects a single in-domain function's body (interproc.
// coverage comes for free from the domain closure) and reports leaf findings; the
// driver (see driver.go) enriches them with the workflow->helper call chain.
package rules

import (
	"github.com/cadence-workflow/go-static-analysis/internal/finding"
	"github.com/cadence-workflow/go-static-analysis/internal/suppress"
)

// Rule IDs (categories) carried on each Finding for output and dedup.
const (
	RuleTime         = "CADENCE_TIME"
	RuleRandom       = "CADENCE_RANDOM"
	RuleEnv          = "CADENCE_ENV"
	RuleConcurrency  = "CADENCE_CONCURRENCY"
	RuleMapIteration = "CADENCE_MAP_ITERATION"
	RuleConfig       = "CADENCE_CONFIG_OVERRIDE"
)

// callMeta describes how to report a forbidden function call.
type callMeta struct {
	RuleID      string
	Severity    string
	Replacement string // workflow-safe alternative, for the message (may be "")
}

func (m callMeta) message(qn string) string {
	if m.Replacement != "" {
		return qn + " is non-deterministic in workflow code; use " + m.Replacement
	}
	return qn + " is non-deterministic in workflow code"
}

// forbiddenCalls maps a fully-qualified function name (cadenceids.QualifiedName)
// to its reporting metadata. The set is closed and type-resolved: a method named
// Now on some user type resolves to "pkg.T.Now" and is absent here, so it never
// trips (spec §8).
var forbiddenCalls = buildForbiddenCalls()

func buildForbiddenCalls() map[string]callMeta {
	m := map[string]callMeta{}

	// §4.1 Time.
	for _, name := range []string{"Now", "Since", "Until"} {
		m["time."+name] = callMeta{RuleTime, finding.SeverityError, "workflow.Now(ctx)"}
	}
	m["time.Sleep"] = callMeta{RuleTime, finding.SeverityError, "workflow.Sleep(ctx, d)"}
	// AfterFunc also fires a wall-clock timer (on its own goroutine).
	for _, name := range []string{"After", "AfterFunc", "Tick", "NewTicker", "NewTimer"} {
		m["time."+name] = callMeta{RuleTime, finding.SeverityError, "workflow.NewTimer(ctx, d)"}
	}

	// §4.2 Randomness. Enumerate the global convenience funcs (precise; excludes
	// constructors like New/NewSource that are not themselves random).
	for _, name := range []string{
		"Int", "Intn", "Int31", "Int31n", "Int63", "Int63n",
		"Uint32", "Uint64", "Float32", "Float64",
		"NormFloat64", "ExpFloat64", "Perm", "Shuffle", "Read",
	} {
		m["math/rand."+name] = callMeta{RuleRandom, finding.SeverityError, "workflow.SideEffect(ctx, ...)"}
	}
	// math/rand/v2 (Go 1.22+) renames several of these and adds generic N.
	for _, name := range []string{
		"Int", "IntN", "Int32", "Int32N", "Int64", "Int64N",
		"Uint", "UintN", "Uint32", "Uint32N", "Uint64", "Uint64N",
		"Float32", "Float64", "NormFloat64", "ExpFloat64",
		"N", "Perm", "Shuffle",
	} {
		m["math/rand/v2."+name] = callMeta{RuleRandom, finding.SeverityError, "workflow.SideEffect(ctx, ...)"}
	}
	for _, name := range []string{"Read", "Int", "Prime", "Text"} {
		m["crypto/rand."+name] = callMeta{RuleRandom, finding.SeverityError, "workflow.SideEffect(ctx, ...)"}
	}

	// §4.5 Environment / IO (stdlib, closed high-signal subset).
	m["os.Getenv"] = callMeta{RuleEnv, finding.SeverityError, "an activity or a workflow input"}

	return m
}

// forbiddenCallMeta resolves the reporting metadata for a qualified function
// name, honoring config overrides: IdentOverrides[qn]==false suppresses a table
// entry; ==true adds one (with a generic config category if not already present).
func forbiddenCallMeta(qn string, cfg *suppress.Config) (callMeta, bool) {
	if qn == "" {
		return callMeta{}, false
	}
	if cfg != nil {
		if v, ok := cfg.IdentOverrides[qn]; ok {
			if !v {
				return callMeta{}, false
			}
			if m, ok := forbiddenCalls[qn]; ok {
				return m, true
			}
			return callMeta{RuleID: RuleConfig, Severity: finding.SeverityError}, true
		}
	}
	m, ok := forbiddenCalls[qn]
	return m, ok
}

// varMeta describes how to report a forbidden package-level variable access.
type varMeta struct {
	RuleID   string
	Severity string
}

// forbiddenVars maps "importpath.Name" of a package-level variable to metadata.
var forbiddenVars = map[string]varMeta{
	"crypto/rand.Reader": {RuleRandom, finding.SeverityError},
	"os.Stdin":           {RuleEnv, finding.SeverityError},
	"os.Stdout":          {RuleEnv, finding.SeverityError},
	"os.Stderr":          {RuleEnv, finding.SeverityError},
	"os.Args":            {RuleEnv, finding.SeverityError},
}
