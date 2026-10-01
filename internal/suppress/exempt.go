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

package suppress

import "go/ast"

// ExemptSet is the set of AST nodes that are exempt from analysis because they
// sit inside a sanctioned escape hatch (e.g. a function literal passed to
// workflow.SideEffect). It mirrors IgnoreSet but is populated by Cadence-aware
// logic in the cadenceids package rather than by comment directives, so this
// type stays free of any Cadence knowledge.
type ExemptSet struct {
	nodes map[ast.Node]bool
}

// NewExemptSet returns an empty ExemptSet ready to be populated with Mark.
func NewExemptSet() *ExemptSet {
	return &ExemptSet{nodes: make(map[ast.Node]bool)}
}

// Mark records n and its entire subtree as exempt, so a finding anchored
// anywhere under n is silenced.
func (s *ExemptSet) Mark(n ast.Node) {
	if s == nil || n == nil {
		return
	}
	ast.Inspect(n, func(x ast.Node) bool {
		if x != nil {
			s.nodes[x] = true
		}
		return true
	})
}

// Contains reports whether n is covered by an exempt subtree.
func (s *ExemptSet) Contains(n ast.Node) bool {
	if s == nil || n == nil {
		return false
	}
	return s.nodes[n]
}
