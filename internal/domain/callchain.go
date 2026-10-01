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
	"sort"

	"golang.org/x/tools/go/types/typeutil"
)

func typeutilCallee(info *types.Info, call *ast.CallExpr) (*types.Func, bool) {
	fn, ok := typeutil.Callee(info, call).(*types.Func)
	return fn, ok
}

func sortedEdges(edges []CallEdge) []CallEdge {
	out := append([]CallEdge(nil), edges...)
	sort.Slice(out, func(i, j int) bool { return out[i].Pos < out[j].Pos })
	return out
}

// CallChain returns an edge path seed -> ... -> target within the domain (BFS,
// shortest by hop count, deterministic by source position). It returns an empty
// slice if target is itself a seed, and nil if target is not reachable / not
// in the domain.
func (r *Result) CallChain(target *types.Func) []CallEdge {
	_, edges := r.chainFrom(target)
	return edges
}

// SeedOf returns the seed workflow function that the shortest domain call chain
// to target originates from. It returns target itself when target is a seed, and
// nil when target is not reachable / not in the domain.
func (r *Result) SeedOf(target *types.Func) *types.Func {
	root, _ := r.chainFrom(target)
	return root
}

// chainFrom performs one BFS from all seeds to target and returns both the seed
// root and the edge path. root is target when target is a seed, and nil when
// target is unreachable / not in the domain; edges is nil in the unreachable
// case and empty when target is itself a seed. CallChain and SeedOf share this
// so they can never disagree.
func (r *Result) chainFrom(target *types.Func) (*types.Func, []CallEdge) {
	if r.Nodes[target] == nil {
		return nil, nil
	}

	type parentEdge struct {
		from *types.Func
		edge CallEdge
	}
	parent := make(map[*types.Func]parentEdge)
	visited := make(map[*types.Func]bool)
	// seedRoot[fn] is the seed that the BFS tree path to fn started from.
	seedRoot := make(map[*types.Func]*types.Func)

	var queue []*types.Func
	for _, s := range r.Seeds {
		if !visited[s] {
			visited[s] = true
			seedRoot[s] = s
			queue = append(queue, s)
		}
	}
	for len(queue) > 0 {
		fn := queue[0]
		queue = queue[1:]
		if fn == target {
			break
		}
		node := r.Nodes[fn]
		if node == nil {
			continue
		}
		for _, e := range sortedEdges(node.Edges) {
			if e.Pruned || r.Nodes[e.Callee] == nil || visited[e.Callee] {
				continue
			}
			visited[e.Callee] = true
			parent[e.Callee] = parentEdge{from: fn, edge: e}
			seedRoot[e.Callee] = seedRoot[fn]
			queue = append(queue, e.Callee)
		}
	}

	if !visited[target] {
		return nil, nil
	}
	chain := []CallEdge{}
	for cur := target; ; {
		p, ok := parent[cur]
		if !ok {
			break // reached a seed
		}
		chain = append([]CallEdge{p.edge}, chain...)
		cur = p.from
	}
	return seedRoot[target], chain
}
