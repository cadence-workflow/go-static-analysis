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

import "go/types"

// IsWorkflowContextType reports whether t is the Cadence workflow context type
// (go.uber.org/cadence/workflow.Context, which is a type alias to the named
// interface go.uber.org/cadence/internal.Context). It is alias-aware and
// tolerant of a single pointer wrapper.
//
// Matching is by Obj().Pkg().Path() + Obj().Name() — never by Type.String() —
// so it is robust regardless of alias materialization (GODEBUG=gotypesalias).
func IsWorkflowContextType(t types.Type) bool {
	if t == nil {
		return false
	}
	t = types.Unalias(t)
	if p, ok := t.(*types.Pointer); ok {
		t = types.Unalias(p.Elem())
	}
	named, ok := t.(*types.Named)
	if !ok {
		return false
	}
	obj := named.Obj()
	if obj == nil || obj.Pkg() == nil {
		return false
	}
	if obj.Name() != TypeContextName {
		return false
	}
	switch obj.Pkg().Path() {
	case PkgInternal, PkgWorkflow:
		return true
	}
	return false
}

// IsWorkflowFunc reports whether fn's first parameter is a workflow context —
// the taint source that places a function in the "workflow domain".
func IsWorkflowFunc(fn *types.Func) bool {
	if fn == nil {
		return false
	}
	sig, ok := fn.Type().(*types.Signature)
	if !ok {
		return false
	}
	params := sig.Params()
	if params.Len() < 1 {
		return false
	}
	return IsWorkflowContextType(params.At(0).Type())
}
