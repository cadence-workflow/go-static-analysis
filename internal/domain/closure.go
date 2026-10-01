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

package domain

import (
	"go/ast"
	"go/types"

	"github.com/cadence-workflow/go-static-analysis/internal/cadenceids"
)

// collectEdges walks a function body and records outgoing call edges. Calls to
// activity/child-workflow boundaries are recorded as a single pruned edge to the
// resolved target (if any) and NOT followed; all other calls are normal edges.
func collectEdges(fd *ast.FuncDecl, info *types.Info) []CallEdge {
	if fd.Body == nil {
		return nil
	}
	var edges []CallEdge
	ast.Inspect(fd.Body, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		callee, ok := typeutilCallee(info, call)
		if !ok {
			return true
		}
		if cadenceids.IsActivityBoundaryCall(callee) {
			// Record the boundary target as a pruned edge; do not descend into it.
			// (Nested calls in *other* args are still visited by ast.Inspect.)
			if ab := cadenceids.ResolveBoundary(call, info); ab.TargetFn != nil {
				edges = append(edges, CallEdge{Callee: ab.TargetFn, Pos: call.Pos(), Pruned: true})
			}
			return true
		}
		edges = append(edges, CallEdge{Callee: callee, Pos: call.Pos(), Pruned: false})
		return true
	})
	return edges
}

// markRegisteredSeeds flags nodes whose functions are registered as workflows.
func markRegisteredSeeds(r *Result, srcs []Source) {
	for _, src := range srcs {
		if src.Info == nil {
			continue
		}
		for _, file := range src.Files {
			for _, rc := range cadenceids.FindRegistrations(file, src.Info) {
				fn, ok := rc.Target.(*types.Func)
				if !ok {
					continue
				}
				if node := r.Nodes[fn]; node != nil {
					node.Seed = true
				}
			}
		}
	}
}

// runClosure marks seeds in-domain and performs a BFS over non-pruned edges into
// indexed (first-party) callees. Cycles terminate via the InDomain visited flag.
func runClosure(r *Result) {
	var queue []*types.Func
	for _, node := range r.order { // deterministic seed order
		if node.Seed {
			node.InDomain = true
			r.Seeds = append(r.Seeds, node.Fn)
			queue = append(queue, node.Fn)
		}
	}
	for len(queue) > 0 {
		fn := queue[0]
		queue = queue[1:]
		node := r.Nodes[fn]
		if node == nil {
			continue
		}
		for _, e := range sortedEdges(node.Edges) {
			if e.Pruned {
				continue
			}
			cn := r.Nodes[e.Callee] // nil => not first-party / no body => leaf
			if cn == nil || cn.InDomain {
				continue
			}
			cn.InDomain = true
			queue = append(queue, e.Callee)
		}
	}
}
