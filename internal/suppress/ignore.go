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
