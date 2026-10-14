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

// Package workflowcheck is a thin go/analysis shim over antipattern.Diagnose,
// so Bucket 1 can be registered with a golangci-lint CI gate.
//
// The detection logic itself lives in the antipattern package, which is
// framework-agnostic. Note that a go/analysis pass is single-package by
// construction, so this shim computes the workflow domain intra-package only.
// Whole-program cross-package reachability — the interprocedural case Bucket 1
// exists to catch — requires the standalone cmd/antipatterncheck binary, which
// loads whole programs through the loader package.
package workflowcheck

import (
	"fmt"
	"go/token"
	"strings"

	"github.com/cadence-workflow/go-static-analysis/internal/antipattern"
	"github.com/cadence-workflow/go-static-analysis/internal/domain"
	"github.com/cadence-workflow/go-static-analysis/internal/finding"
	"github.com/cadence-workflow/go-static-analysis/internal/suppress"
	"golang.org/x/tools/go/analysis"
)

// ConfigPath is the optional path to a YAML suppression/override config, bound to
// the analyzer's -config flag.
var ConfigPath string

// Analyzer is the go/analysis entry point for Bucket 1.
var Analyzer = &analysis.Analyzer{
	Name: "workflowcheck",
	Doc:  "reports non-deterministic constructs reachable from Cadence workflow functions",
	Run:  run,
}

func init() {
	Analyzer.Flags.StringVar(&ConfigPath, "config", "", "path to a YAML suppression/override config")
}

func run(pass *analysis.Pass) (interface{}, error) {
	cfg, err := suppress.LoadConfig(ConfigPath)
	if err != nil {
		return nil, err
	}
	src := domain.Source{
		Fset:  pass.Fset,
		Files: pass.Files,
		Info:  pass.TypesInfo,
		Pkg:   pass.Pkg,
	}
	findings, err := antipattern.Diagnose([]domain.Source{src}, cfg)
	if err != nil {
		return nil, err
	}
	for i := range findings {
		f := &findings[i]
		pass.Report(analysis.Diagnostic{
			Pos:     f.Target,
			Message: detail(f, pass.Fset),
		})
	}
	return nil, nil
}

// detail is the headline plus an indented call chain, flattened into the single
// string an analysis.Diagnostic carries. (The richer finding.Finding.Render is
// what the standalone binaries use; this exists only for the go/analysis shape.)
func detail(f *finding.Finding, fset *token.FileSet) string {
	var b strings.Builder
	if f.Sev() == finding.SeverityWarning {
		b.WriteString("[warning] ")
	}
	if f.RuleID != "" {
		fmt.Fprintf(&b, "[%s] ", f.RuleID)
	}
	b.WriteString(f.Message)
	for _, r := range f.Chain {
		loc := ""
		if p := fset.Position(r.Pos()); p.IsValid() {
			loc = fmt.Sprintf(" (%s)", p)
		}
		fmt.Fprintf(&b, "\n\t-> %s%s", r.Describe(), loc)
	}
	return b.String()
}
