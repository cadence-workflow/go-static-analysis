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
