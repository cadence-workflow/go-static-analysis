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

// Package suppress handles finding suppression: the inline //nondet:ignore
// directive and a YAML config for identifier overrides.
package suppress

import (
	"go/ast"
	"go/token"
	"strings"
)

// IgnoreDirective is the comment developers write to silence findings on a node
// (and its subtree). A trailing reason after the directive is allowed and
// encouraged, e.g. `x := time.Now() //nondet:ignore known-safe: warm-up only`.
//
// It is this analyzer's own directive, not a standard Go one and not //nolint,
// so it is documented for users in the top-level README's escape-hatches section.
const IgnoreDirective = "//nondet:ignore"

// ignoreToken is the directive with comment slashes and spaces normalized away.
const ignoreToken = "nondet:ignore"

// IgnoreSet is the set of AST nodes covered by an ignore directive.
type IgnoreSet struct {
	nodes map[ast.Node]bool
}

// Contains reports whether n is covered by an ignore directive.
func (s *IgnoreSet) Contains(n ast.Node) bool {
	if s == nil || n == nil {
		return false
	}
	return s.nodes[n]
}

// BuildIgnoreSet associates //nondet:ignore comments with the nodes they
// annotate (via ast.NewCommentMap) and marks each such node together with its
// entire subtree, so a finding anchored anywhere under the directive is silenced.
func BuildIgnoreSet(fset *token.FileSet, file *ast.File) *IgnoreSet {
	s := &IgnoreSet{nodes: make(map[ast.Node]bool)}
	cmap := ast.NewCommentMap(fset, file, file.Comments)
	for node, groups := range cmap {
		for _, g := range groups {
			if groupHasDirective(g) {
				ast.Inspect(node, func(n ast.Node) bool {
					if n != nil {
						s.nodes[n] = true
					}
					return true
				})
				break
			}
		}
	}
	return s
}

func groupHasDirective(g *ast.CommentGroup) bool {
	for _, c := range g.List {
		text := strings.TrimSpace(strings.TrimLeft(c.Text, "/"))
		if strings.HasPrefix(text, ignoreToken) {
			return true
		}
	}
	return false
}
