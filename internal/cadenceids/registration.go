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

package cadenceids

import (
	"go/ast"
	"go/types"

	"golang.org/x/tools/go/types/typeutil"
)

// RegistrationCall describes a resolved workflow-registration call site.
type RegistrationCall struct {
	Call   *ast.CallExpr
	Callee *types.Func  // the Register* func/method
	Target types.Object // the registered workflow *types.Func, if statically resolvable (else nil)
}

// IsRegistrationCallee reports whether callee is one of the four workflow
// registration entry points:
//   - worker.RegisterWorkflow / worker.RegisterWorkflowWithOptions (interface methods)
//   - workflow.Register / workflow.RegisterWithOptions (deprecated package funcs)
func IsRegistrationCallee(callee *types.Func) bool {
	path, name := pkgPathAndName(callee)
	switch path {
	case PkgWorker:
		return name == "RegisterWorkflow" || name == "RegisterWorkflowWithOptions"
	case PkgWorkflow:
		return name == "Register" || name == "RegisterWithOptions"
	}
	return false
}

// FindRegistrations walks a file's AST and returns every workflow-registration
// call, resolving the registered function object where it is a named func.
func FindRegistrations(file *ast.File, info *types.Info) []RegistrationCall {
	var out []RegistrationCall
	ast.Inspect(file, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		fn, ok := typeutil.Callee(info, call).(*types.Func)
		if !ok || !IsRegistrationCallee(fn) {
			return true
		}
		rc := RegistrationCall{Call: call, Callee: fn}
		if len(call.Args) >= 1 {
			rc.Target = resolveFuncObject(call.Args[0], info)
		}
		out = append(out, rc)
		return true
	})
	return out
}

// resolveFuncObject returns the *types.Func an expression refers to, when the
// expression statically names a function (identifier or selector). Function
// literals and values held in variables are not resolvable and return nil.
func resolveFuncObject(expr ast.Expr, info *types.Info) types.Object {
	switch e := expr.(type) {
	case *ast.Ident:
		if obj, ok := info.Uses[e]; ok {
			if fn, ok := obj.(*types.Func); ok {
				return fn
			}
		}
	case *ast.SelectorExpr:
		if sel, ok := info.Selections[e]; ok {
			if fn, ok := sel.Obj().(*types.Func); ok {
				return fn
			}
		}
		if obj, ok := info.Uses[e.Sel]; ok {
			if fn, ok := obj.(*types.Func); ok {
				return fn
			}
		}
	}
	return nil
}
