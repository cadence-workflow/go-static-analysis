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

// Package ruleset defines the seam that the bucket analyzers plug into. Phase 1
// ships only the interface and registry — no concrete rules. A Rule inspects one
// in-domain function and returns findings; the domain engine and suppression are
// supplied via RuleContext.
package ruleset

import (
	"go/ast"
	"go/token"
	"go/types"

	"github.com/cadence-workflow/go-static-analysis/internal/domain"
	"github.com/cadence-workflow/go-static-analysis/internal/finding"
	"github.com/cadence-workflow/go-static-analysis/internal/suppress"
)

// RuleContext carries everything a rule needs to check one in-domain function.
type RuleContext struct {
	Fn     *types.Func
	Decl   *ast.FuncDecl
	Info   *types.Info
	Fset   *token.FileSet
	Domain *domain.Result
	Ignore *suppress.IgnoreSet // //nondet:ignore directives (comment-scoped)
	Exempt *suppress.ExemptSet // escape-hatched subtrees, e.g. SideEffect args
	Config *suppress.Config    // identifier overrides + severity config
}

// Rule inspects a single in-domain function and reports findings.
type Rule interface {
	ID() string
	Check(rc RuleContext) []finding.Finding
}

// Registry is an ordered collection of rules.
type Registry struct {
	rules []Rule
}

// Add registers a rule.
func (r *Registry) Add(rule Rule) { r.rules = append(r.rules, rule) }

// Rules returns the registered rules in registration order.
func (r *Registry) Rules() []Rule { return r.rules }

// Run executes every rule against the context and concatenates their findings.
func (r *Registry) Run(rc RuleContext) []finding.Finding {
	var out []finding.Finding
	for _, rule := range r.rules {
		out = append(out, rule.Check(rc)...)
	}
	return out
}
