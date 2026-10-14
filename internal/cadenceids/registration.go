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
