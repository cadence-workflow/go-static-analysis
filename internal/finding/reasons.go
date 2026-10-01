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

package finding

import (
	"fmt"
	"go/token"
	"go/types"
)

// Concurrency reason kinds.
const (
	ConcurrencyGo     = "go"
	ConcurrencySend   = "send"
	ConcurrencyRecv   = "recv"
	ConcurrencyRange  = "range"
	ConcurrencySelect = "select"
	ConcurrencyClose  = "close"
	ConcurrencyMake   = "make"
)

// ReasonFuncCall reports that the subject calls another function that is
// (transitively) non-deterministic. Callee is the called function.
type ReasonFuncCall struct {
	Callee *types.Func
	Site   token.Pos
}

func (r ReasonFuncCall) Describe() string {
	name := "a non-deterministic function"
	if r.Callee != nil {
		name = r.Callee.FullName()
	}
	return "calls " + name
}
func (r ReasonFuncCall) Pos() token.Pos { return r.Site }

// ReasonVarAccess reports that the subject reads a non-deterministic
// package-level variable.
type ReasonVarAccess struct {
	Var  *types.Var
	Site token.Pos
}

func (r ReasonVarAccess) Describe() string {
	name := "a non-deterministic variable"
	if r.Var != nil {
		if p := r.Var.Pkg(); p != nil {
			name = p.Path() + "." + r.Var.Name()
		} else {
			name = r.Var.Name()
		}
	}
	return "accesses " + name
}
func (r ReasonVarAccess) Pos() token.Pos { return r.Site }

// ReasonConcurrency reports that the subject uses a native Go concurrency
// construct instead of the workflow-safe equivalent. Kind is one of the
// Concurrency* constants.
type ReasonConcurrency struct {
	Kind string
	Site token.Pos
}

func (r ReasonConcurrency) Describe() string {
	switch r.Kind {
	case ConcurrencyGo:
		return "starts a goroutine with `go` (use workflow.Go)"
	case ConcurrencySend:
		return "sends on a native channel (use workflow.Channel)"
	case ConcurrencyRecv:
		return "receives from a native channel (use workflow.Channel)"
	case ConcurrencyRange:
		return "ranges over a native channel (use workflow.Channel)"
	case ConcurrencySelect:
		return "uses a native select statement (use workflow.NewSelector)"
	case ConcurrencyClose:
		return "closes a native channel (use workflow.Channel)"
	case ConcurrencyMake:
		return "makes a native channel (use workflow.NewChannel)"
	default:
		return fmt.Sprintf("uses a native concurrency construct (%s)", r.Kind)
	}
}
func (r ReasonConcurrency) Pos() token.Pos { return r.Site }

// ReasonMapRange reports that the subject ranges over a map, whose iteration
// order is randomized by Go and therefore non-deterministic.
type ReasonMapRange struct {
	Site token.Pos
}

func (r ReasonMapRange) Describe() string {
	return "ranges over a map - nondeterministic iteration order"
}
func (r ReasonMapRange) Pos() token.Pos { return r.Site }

// ReasonDecl reports that the subject is itself declared non-deterministic
// (a leaf reason, e.g. time.Now is on the forbidden list).
type ReasonDecl struct {
	Obj  types.Object
	Site token.Pos
}

func (r ReasonDecl) Describe() string {
	name := "non-deterministic declaration"
	if r.Obj != nil {
		name = r.Obj.Name()
		if p := r.Obj.Pkg(); p != nil {
			name = p.Path() + "." + r.Obj.Name()
		}
	}
	return "declared non-deterministic: " + name
}
func (r ReasonDecl) Pos() token.Pos { return r.Site }

// ReasonSkeletonDelta (Bucket 2): a workflow's decision skeleton changed across
// revisions in a way that affects recorded history. Kind is the delta/verdict
// label; OldDesc/NewDesc summarize the changed decision site(s).
//
// Loc carries the location ALREADY rendered by the producer, because bucket 2
// holds one FileSet per revision and Render is given only the NEW one — see the
// Located interface. Site remains the raw position for programmatic consumers;
// it is only resolved against Render's FileSet when Loc is empty, and a delta
// anchored in the OLD revision therefore leaves Site unset.
type ReasonSkeletonDelta struct {
	Kind    string
	OldDesc string
	NewDesc string
	Site    token.Pos
	Loc     string
}

func (r ReasonSkeletonDelta) Describe() string {
	switch {
	case r.OldDesc != "" && r.NewDesc != "":
		return r.Kind + ": " + r.OldDesc + " -> " + r.NewDesc
	case r.NewDesc != "":
		return r.Kind + ": " + r.NewDesc
	case r.OldDesc != "":
		return r.Kind + ": " + r.OldDesc
	default:
		return r.Kind
	}
}
func (r ReasonSkeletonDelta) Pos() token.Pos { return r.Site }

// Location implements Located. Empty when the producer had nothing honest to
// render, in which case the reason prints with no location.
func (r ReasonSkeletonDelta) Location() string { return r.Loc }

// Compile-time assurance that all reason types satisfy Reason.
var (
	_ Reason = ReasonFuncCall{}
	_ Reason = ReasonVarAccess{}
	_ Reason = ReasonConcurrency{}
	_ Reason = ReasonMapRange{}
	_ Reason = ReasonDecl{}
	_ Reason = ReasonSkeletonDelta{}

	// Only bucket 2 renders its own locations; every other reason type
	// deliberately does NOT implement Located, keeping bucket 1's output format
	// untouched (dt_filter_to_added in the shadow job parses it).
	_ Located = ReasonSkeletonDelta{}
)
