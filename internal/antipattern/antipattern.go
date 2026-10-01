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

// Package antipattern implements Bucket 1: it reports non-deterministic
// constructs (time.*, rand.*, native concurrency, map iteration, ...) reachable
// from any Cadence workflow function, with the interprocedural call chain to each.
//
// It is the Bucket 1 counterpart to versiongate, and like that package it is
// framework-agnostic: it reads domain.Source and returns finding.Finding, with no
// dependency on go/analysis. That is what lets it serve both the standalone
// binary (cmd/antipatterncheck, which loads whole programs and so resolves
// cross-package reachability) and the thin go/analysis shim in
// analyzer/workflowcheck (which a golangci-lint CI gate can register, at the cost of
// being limited to one package per pass).
package antipattern

import (
	"go/ast"
	"go/types"

	"github.com/cadence-workflow/go-static-analysis/internal/cadenceids"
	"github.com/cadence-workflow/go-static-analysis/internal/domain"
	"github.com/cadence-workflow/go-static-analysis/internal/finding"
	"github.com/cadence-workflow/go-static-analysis/internal/rules"
	"github.com/cadence-workflow/go-static-analysis/internal/ruleset"
	"github.com/cadence-workflow/go-static-analysis/internal/suppress"
)

// Diagnose computes the workflow domain over srcs and runs the Bucket 1 rule set
// over every in-domain function, returning all findings. cfg may be nil.
func Diagnose(srcs []domain.Source, cfg *suppress.Config) ([]finding.Finding, error) {
	res, err := (&domain.Engine{}).Compute(srcs)
	if err != nil {
		return nil, err
	}

	// Index each function declaration to its file (for the per-file ignore set)
	// and its type info (for the per-function exempt set and rule checks).
	ignoreByFile := map[*ast.File]*suppress.IgnoreSet{}
	declInfo := map[*ast.FuncDecl]*types.Info{}
	declFile := map[*ast.FuncDecl]*ast.File{}
	for _, src := range srcs {
		for _, file := range src.Files {
			ignoreByFile[file] = suppress.BuildIgnoreSet(src.Fset, file)
			for _, d := range file.Decls {
				if fd, ok := d.(*ast.FuncDecl); ok {
					declInfo[fd] = src.Info
					declFile[fd] = file
				}
			}
		}
	}

	reg := rules.AntipatternRegistry()
	var out []finding.Finding
	for _, node := range res.DomainFuncs() {
		fd := node.Decl
		if fd == nil {
			continue
		}
		info := declInfo[fd]
		rc := ruleset.RuleContext{
			Fn:     node.Fn,
			Decl:   fd,
			Info:   info,
			Fset:   res.Fset,
			Domain: res,
			Ignore: ignoreByFile[declFile[fd]],
			Exempt: cadenceids.BuildExemptSet(fd, info),
			Config: cfg,
		}
		out = append(out, rules.Run(reg, rc)...)
	}
	return out, nil
}
