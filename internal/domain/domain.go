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

// Package domain computes the "workflow domain": the set of functions that run
// as part of a Cadence workflow's deterministic execution. It seeds from
// workflow entry points (functions taking workflow.Context, plus registered
// workflows) and closes over the call graph, pruning at activity/child-workflow
// boundaries.
//
// It is framework-agnostic — it operates on []*packages.Package and go/types,
// with no dependency on go/analysis — so it is reusable by both the
// go/analysis-based bucket 1 and the standalone git-aware bucket 2 binary.
package domain

import (
	"go/ast"
	"go/token"
	"go/types"

	"github.com/cadence-workflow/go-static-analysis/internal/cadenceids"
)

// CallEdge is one outgoing call from a domain function to a callee.
type CallEdge struct {
	Callee *types.Func
	Pos    token.Pos // the call site
	Pruned bool      // true if an activity/child-workflow boundary (not descended)
}

// FuncNode is a first-party function we indexed, with its domain membership and
// outgoing edges (used to render call chains for findings).
type FuncNode struct {
	Fn       *types.Func
	Decl     *ast.FuncDecl
	InDomain bool
	Seed     bool
	Edges    []CallEdge
	Pos      token.Pos
}

// Result is the computed workflow domain over a set of packages.
type Result struct {
	Fset  *token.FileSet
	Nodes map[*types.Func]*FuncNode
	Seeds []*types.Func // deterministic order: package slice order, then source position
	order []*FuncNode   // all indexed nodes in deterministic order
}

// Engine holds computation configuration. (Config knobs land here later.)
type Engine struct{}

// Compute runs the two-pass closure over the given sources and returns the
// domain. Ordering is deterministic: sources are processed in slice order and
// functions within a source in source order — a property bucket 2 relies on.
func (e *Engine) Compute(srcs []Source) (*Result, error) {
	r := &Result{Nodes: make(map[*types.Func]*FuncNode)}
	if len(srcs) > 0 {
		r.Fset = srcs[0].Fset
	}

	// Pass A1: index every first-party function; collect its edges; flag
	// signature-based seeds (first param is workflow.Context).
	for _, src := range srcs {
		if src.Info == nil {
			continue
		}
		for _, file := range src.Files {
			for _, decl := range file.Decls {
				fd, ok := decl.(*ast.FuncDecl)
				if !ok {
					continue
				}
				fn, _ := src.Info.Defs[fd.Name].(*types.Func)
				if fn == nil {
					continue
				}
				node := &FuncNode{
					Fn:    fn,
					Decl:  fd,
					Pos:   fn.Pos(),
					Edges: collectEdges(fd, src.Info),
				}
				if cadenceids.IsWorkflowFunc(fn) {
					node.Seed = true
				}
				r.Nodes[fn] = node
				r.order = append(r.order, node)
			}
		}
	}

	// Pass A2: registration-based seeds (worker.RegisterWorkflow*, workflow.Register*).
	markRegisteredSeeds(r, srcs)

	// Pass B: transitive closure from seeds, pruning at activity boundaries.
	runClosure(r)

	return r, nil
}

// InDomain reports whether fn is part of the workflow domain.
func (r *Result) InDomain(fn *types.Func) bool {
	n := r.Nodes[fn]
	return n != nil && n.InDomain
}

// DomainFuncs returns all in-domain functions in deterministic order.
func (r *Result) DomainFuncs() []*FuncNode {
	var out []*FuncNode
	for _, n := range r.order {
		if n.InDomain {
			out = append(out, n)
		}
	}
	return out
}
