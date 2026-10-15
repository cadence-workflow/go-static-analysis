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

package versiongate

import (
	"go/ast"
	"go/types"
	"strings"

	"github.com/cadence-workflow/go-static-analysis/internal/cadenceids"
	"github.com/cadence-workflow/go-static-analysis/internal/domain"
	"github.com/cadence-workflow/go-static-analysis/internal/skeleton"
)

// This file holds the per-revision setup shared by every entry point in this
// package — Diagnose/DiagnoseTimed (analyze.go), DebugDump (debug.go) and
// DiffView (diffview.go) all index a revision, extract its skeletons, normalize
// the keys, and pick the entry seeds the same way. They live here rather than in
// analyze.go so it is clear they belong to no single caller.

// indexRevision computes the domain and the decl→Info side-table (FuncNode does
// not carry its owning Info, so skeleton extraction needs this map).
func indexRevision(srcs []domain.Source) (*domain.Result, map[*ast.FuncDecl]*types.Info, error) {
	res, err := (&domain.Engine{}).Compute(srcs)
	if err != nil {
		return nil, nil, err
	}
	declInfo := map[*ast.FuncDecl]*types.Info{}
	for _, src := range srcs {
		if src.Info == nil {
			continue
		}
		for _, f := range src.Files {
			for _, d := range f.Decls {
				if fd, ok := d.(*ast.FuncDecl); ok {
					declInfo[fd] = src.Info
				}
			}
		}
	}
	return res, declInfo, nil
}

// entrySeedFuncs returns the workflow ENTRY seeds (seeds not called by any other
// in-domain function), keyed by normalized qualified name. Helpers that take
// workflow.Context are seeds too, but they are diffed only as inlined into their
// callers — never independently — so they are excluded here.
func entrySeedFuncs(res *domain.Result, root string) map[string]*types.Func {
	called := map[*types.Func]bool{}
	for _, n := range res.DomainFuncs() {
		for _, e := range n.Edges {
			if !e.Pruned {
				called[e.Callee] = true
			}
		}
	}
	out := map[string]*types.Func{}
	for _, n := range res.DomainFuncs() {
		if !n.Seed || called[n.Fn] {
			continue
		}
		if qn := cadenceids.QualifiedName(n.Fn); qn != "" {
			out[normalizeKey(qn, root)] = n.Fn
		}
	}
	return out
}

func normalizeSkels(skels map[string]*skeleton.DecisionSkeleton, root string) map[string]*skeleton.DecisionSkeleton {
	out := make(map[string]*skeleton.DecisionSkeleton, len(skels))
	for qn, sk := range skels {
		normalizeTree(sk.Root, root)
		out[normalizeKey(qn, root)] = sk
	}
	return out
}

// normalizeTree strips the revision-root prefix from decision targets and helper
// call keys, so identical decisions in two revisions compare equal despite the
// differing import path of paired testdata trees (a no-op under real git, where
// both revisions share the module path).
func normalizeTree(n *skeleton.Node, root string) {
	if n == nil {
		return
	}
	if n.Decision != nil {
		n.Decision.Target = normalizeKey(n.Decision.Target, root)
	}
	if n.CallKey != "" {
		n.CallKey = normalizeKey(n.CallKey, root)
	}
	for _, c := range n.Children {
		normalizeTree(c, root)
	}
}

// normalizeKey strips a revision-root import-path prefix so the same workflow in
// two revisions maps to the same key.
func normalizeKey(qn, root string) string {
	if root != "" && strings.HasPrefix(qn, root) {
		return qn[len(root):]
	}
	return qn
}
