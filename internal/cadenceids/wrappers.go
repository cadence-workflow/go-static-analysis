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

// IsDeterministicWrapper reports whether fn is one of the workflow-package
// deterministic replacement functions (workflow.Now, workflow.Go, etc.).
func IsDeterministicWrapper(fn *types.Func) bool {
	path, name := pkgPathAndName(fn)
	if path != PkgWorkflow {
		return false
	}
	return DeterministicWrappers[name]
}

// AcceptsNonDeterministicParams reports whether fn is a function whose
// non-context arguments must not be treated as workflow-domain calls (activity/
// child-workflow boundaries and SideEffect escape hatches).
func AcceptsNonDeterministicParams(fn *types.Func) bool {
	if fn == nil {
		return false
	}
	return AcceptsNonDeterministicParameters[QualifiedName(fn)]
}
