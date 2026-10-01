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
