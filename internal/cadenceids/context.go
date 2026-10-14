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
