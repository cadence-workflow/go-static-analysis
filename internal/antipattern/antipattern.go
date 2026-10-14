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
			Exempt: cadenceids.BuildExemptSet(fd, info, cfg),
			Config: cfg,
		}
		out = append(out, rules.Run(reg, rc)...)
	}
	return out, nil
}
