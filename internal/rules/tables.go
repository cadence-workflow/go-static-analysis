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
	for _, name := range []string{"After", "Tick", "NewTicker", "NewTimer"} {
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
