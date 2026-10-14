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

import (
	"go/ast"
	"go/parser"
	"go/token"
	"testing"
)

func TestExemptSet_Contains(t *testing.T) {
	const src = `package p
func f() {
	a := 1
	_ = a
}`
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "p.go", src, 0)
	if err != nil {
		t.Fatal(err)
	}
	decl := file.Decls[0].(*ast.FuncDecl)

	// nil receiver and empty set contain nothing.
	var nilSet *ExemptSet
	if nilSet.Contains(decl) {
		t.Error("nil ExemptSet.Contains should be false")
	}
	s := NewExemptSet()
	if s.Contains(decl) {
		t.Error("empty set should contain nothing")
	}

	// Marking the FuncDecl covers its whole subtree, including nested statements.
	s.Mark(decl)
	if !s.Contains(decl) {
		t.Error("marked node should be contained")
	}
	var child ast.Node
	ast.Inspect(decl.Body, func(n ast.Node) bool {
		if _, ok := n.(*ast.AssignStmt); ok && child == nil {
			child = n
		}
		return true
	})
	if child == nil {
		t.Fatal("expected to find an assignment statement child")
	}
	if !s.Contains(child) {
		t.Error("child node under a marked subtree should be contained")
	}
}
