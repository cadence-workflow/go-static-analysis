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
