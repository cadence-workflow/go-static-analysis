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

func TestBuildIgnoreSet(t *testing.T) {
	src := `package p

func f() {
	g() //nondet:ignore known-safe
	h()
}

func g() {}
func h() {}
`
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "p.go", src, parser.ParseComments)
	if err != nil {
		t.Fatal(err)
	}
	is := BuildIgnoreSet(fset, file)

	var gCall, hCall *ast.CallExpr
	ast.Inspect(file, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		if id, ok := call.Fun.(*ast.Ident); ok {
			switch id.Name {
			case "g":
				gCall = call
			case "h":
				hCall = call
			}
		}
		return true
	})
	if gCall == nil || hCall == nil {
		t.Fatal("could not find g() and h() calls")
	}
	if !is.Contains(gCall) {
		t.Error("g() call should be covered by //nondet:ignore")
	}
	if is.Contains(hCall) {
		t.Error("h() call should NOT be ignored")
	}
}

func TestLoadConfigEmptyPath(t *testing.T) {
	c, err := LoadConfig("")
	if err != nil {
		t.Fatal(err)
	}
	if c == nil {
		t.Fatal("expected non-nil config for empty path")
	}
}
