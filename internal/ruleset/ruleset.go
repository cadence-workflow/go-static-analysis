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
