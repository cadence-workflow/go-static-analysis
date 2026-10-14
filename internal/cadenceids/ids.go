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

// Package cadenceids is the identity layer of the analyzer: it recognizes the
// Cadence Go client API by fully-qualified type/function identity (package path
// + name), never by string/name heuristics. It operates purely on go/types and
// go/ast so it can be reused by both a go/analysis-based analyzer and a
// standalone whole-program binary.
package cadenceids

import (
	"go/types"
)

// Cadence package import paths.
const (
	PkgWorkflow = "go.uber.org/cadence/workflow"
	PkgWorker   = "go.uber.org/cadence/worker"
	PkgInternal = "go.uber.org/cadence/internal"

	// TypeContextName is the name of the workflow context type in both the
	// public workflow package (as an alias) and the internal package (the
	// underlying named interface).
	TypeContextName = "Context"
)

// DeterministicWrappers is the set of workflow-package functions that are the
// sanctioned deterministic replacements for native Go constructs. Keyed by the
// unqualified function name (all live in PkgWorkflow).
var DeterministicWrappers = map[string]bool{
	"Now":                true,
	"Sleep":              true,
	"NewTimer":           true,
	"Go":                 true,
	"GoNamed":            true,
	"NewChannel":         true,
	"NewBufferedChannel": true,
	"NewNamedChannel":    true,
	"NewSelector":        true,
	"NewNamedSelector":   true,
	"NewWaitGroup":       true,
	"NewFuture":          true,
	"Await":              true,
	"SideEffect":         true,
	"MutableSideEffect":  true,
	"GetVersion":         true,
}

// AcceptsNonDeterministicParameters lists functions whose non-context arguments
// must NOT be treated as workflow-domain calls / descended into. These are the
// activity/child-workflow boundaries and the SideEffect escape hatches. Keyed by
// fully-qualified name (see QualifiedName).
var AcceptsNonDeterministicParameters = map[string]bool{
	PkgWorkflow + ".ExecuteActivity":      true,
	PkgWorkflow + ".ExecuteLocalActivity": true,
	PkgWorkflow + ".ExecuteChildWorkflow": true,
	PkgWorkflow + ".SideEffect":           true,
	PkgWorkflow + ".MutableSideEffect":    true,
}

// pkgPathAndName returns (importpath, name) for a func, or ("","") if unknown.
func pkgPathAndName(fn *types.Func) (string, string) {
	if fn == nil || fn.Pkg() == nil {
		return "", ""
	}
	return fn.Pkg().Path(), fn.Name()
}
