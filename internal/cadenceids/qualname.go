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

// QualifiedName returns a stable, fully-qualified name for a function:
//   - package-level func:  "importpath.Name"        e.g. "go.uber.org/cadence/workflow.Now"
//   - method:              "importpath.Recv.Method"  e.g. "time.Timer.Stop"
//
// It returns "" if fn or its package is nil. It never uses Type.String(), so it
// is stable across alias materialization and formatting differences.
func QualifiedName(fn *types.Func) string {
	if fn == nil || fn.Pkg() == nil {
		return ""
	}
	if sig, ok := fn.Type().(*types.Signature); ok && sig.Recv() != nil {
		if recv := recvTypeName(sig.Recv().Type()); recv != "" {
			return fn.Pkg().Path() + "." + recv + "." + fn.Name()
		}
	}
	return fn.Pkg().Path() + "." + fn.Name()
}

// recvTypeName returns the receiver's named type name, stripping a pointer and
// resolving aliases. Empty if it can't be determined.
func recvTypeName(t types.Type) string {
	t = types.Unalias(t)
	if p, ok := t.(*types.Pointer); ok {
		t = types.Unalias(p.Elem())
	}
	if named, ok := t.(*types.Named); ok && named.Obj() != nil {
		return named.Obj().Name()
	}
	return ""
}
