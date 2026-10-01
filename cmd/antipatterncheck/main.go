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

// Command antipatterncheck is the Bucket 1 checker: it reports non-deterministic
// constructs (time.*, rand.*, native concurrency, map iteration, ...) reachable
// from any Cadence workflow function, with the interprocedural call chain to each.
//
// It is the Bucket 1 counterpart to cmd/versiongatecheck. It prints every finding
// with its call chain, a per-rule tally, and a coverage summary.
//
// Usage:
//
//	# Load the target in place in GOPATH mode, with a stub overlay supplying
//	# go.uber.org/cadence. Unresolved dependencies are skipped (a miss, never a
//	# false alarm), so findings are a lower bound.
//	antipatterncheck -gopath <overlay>:<sourceRoot> [-config path] <import-path>...
//
//	# Load a directory in module mode.
//	antipatterncheck [-config path] <dir> [pattern...]   # default pattern ./...
//
// Add -domain to any mode to print the computed workflow domain (which functions
// are reachable from a workflow entry point) instead of running the rules — the
// first thing to check when a finding you expected does not appear.
package main

import (
	"flag"
	"fmt"
	"go/token"
	"os"
	"sort"
	"strings"

	"github.com/cadence-workflow/go-static-analysis/internal/antipattern"
	"github.com/cadence-workflow/go-static-analysis/internal/domain"
	"github.com/cadence-workflow/go-static-analysis/internal/finding"
	"github.com/cadence-workflow/go-static-analysis/internal/loader"
	"github.com/cadence-workflow/go-static-analysis/internal/suppress"
	"golang.org/x/tools/go/packages"
)

func main() {
	configPath := flag.String("config", "", "path to a YAML suppression/override config")
	gopath := flag.String("gopath", "", "GOPATH roots (OS-path-list separated) to load in GOPATH mode; when set, positional args are import-path patterns")
	domainFlag := flag.Bool("domain", false, "instead of running the rules, print the computed workflow domain (one line per in-domain function); works with every load mode")
	flag.Usage = func() {
		fmt.Fprintln(os.Stderr, "Usage:")
		fmt.Fprintln(os.Stderr, "  antipatterncheck -gopath <overlay>:<sourceRoot> [-config path] <import-path>...  # GOPATH mode")
		fmt.Fprintln(os.Stderr, "  antipatterncheck [-config path] <dir> [pattern...]                             # module mode")
		fmt.Fprintln(os.Stderr, "\nRuns the Bucket 1 analyzer. Both modes use a best-effort loader that tolerates")
		fmt.Fprintln(os.Stderr, "packages which cannot be fully type-checked in isolation, so findings are a lower bound.")
	}
	flag.Parse()

	if *gopath != "" {
		patterns := flag.Args()
		if len(patterns) == 0 {
			fmt.Fprintln(os.Stderr, "antipatterncheck: -gopath mode needs at least one import-path pattern")
			flag.Usage()
			os.Exit(2)
		}
		roots := strings.Split(*gopath, string(os.PathListSeparator))
		os.Exit(runGOPATH(roots, *configPath, patterns, *domainFlag))
	}

	if flag.NArg() < 1 {
		flag.Usage()
		os.Exit(2)
	}
	dir := flag.Arg(0)
	patterns := flag.Args()[1:]
	os.Exit(runModule(dir, *configPath, patterns, *domainFlag))
}

// runModule loads a single directory as a module (best-effort) and reports.
func runModule(dir, configPath string, patterns []string, domainMode bool) int {
	cfg, err := suppress.LoadConfig(configPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "antipatterncheck: config: %v\n", err)
		return 2
	}
	pkgs, withErrs, err := loader.LoadBestEffort(dir, patterns...)
	if err != nil {
		fmt.Fprintf(os.Stderr, "antipatterncheck: load: %v\n", err)
		return 2
	}
	return report(pkgs, withErrs, cfg, domainMode)
}

// runGOPATH loads import-path patterns from GOPATH-style roots (best-effort) and
// reports. It resolves the source tree in place plus a Cadence stub overlay.
func runGOPATH(roots []string, configPath string, patterns []string, domainMode bool) int {
	cfg, err := suppress.LoadConfig(configPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "antipatterncheck: config: %v\n", err)
		return 2
	}
	pkgs, withErrs, err := loader.LoadGOPATHBestEffort(roots, patterns...)
	if err != nil {
		fmt.Fprintf(os.Stderr, "antipatterncheck: load: %v\n", err)
		return 2
	}
	return report(pkgs, withErrs, cfg, domainMode)
}

// reportDomain prints the computed workflow domain — one line per function that
// is reachable from a workflow entry point — instead of running any rule. It is
// the diagnostic to reach for when an expected finding does not appear: if the
// enclosing function is absent here, the domain closure (not the rule) is why.
func reportDomain(srcs []domain.Source, fset *token.FileSet) int {
	res, err := (&domain.Engine{}).Compute(srcs)
	if err != nil {
		fmt.Fprintf(os.Stderr, "antipatterncheck: domain: %v\n", err)
		return 2
	}
	n := 0
	for _, node := range res.DomainFuncs() {
		fmt.Printf("%s: workflow-domain: %s\n", fset.Position(node.Fn.Pos()), node.Fn.Name())
		n++
	}
	fmt.Fprintf(os.Stderr, "\n%d function(s) in the workflow domain\n", n)
	return 0
}

// report runs the analyzer over the loaded packages and prints findings, a
// per-rule tally, and a coverage summary. Exit code 1 if any error-severity
// finding was emitted, else 0.
func report(pkgs []*packages.Package, withErrs int, cfg *suppress.Config, domainMode bool) int {
	srcs := loader.Sources(pkgs)
	if domainMode {
		return reportDomain(srcs, fsetOf(pkgs))
	}
	findings, err := antipattern.Diagnose(srcs, cfg)
	if err != nil {
		fmt.Fprintf(os.Stderr, "antipatterncheck: analyze: %v\n", err)
		return 2
	}

	// Positions render against the single shared FileSet from this load call.
	var fset = fsetOf(pkgs)

	// Stable output: sort findings by rule then by file:line.
	sort.SliceStable(findings, func(i, j int) bool {
		if findings[i].RuleID != findings[j].RuleID {
			return findings[i].RuleID < findings[j].RuleID
		}
		return fset.Position(findings[i].Target).String() < fset.Position(findings[j].Target).String()
	})

	byRule := map[string]int{}
	errs, warns := 0, 0
	for i := range findings {
		f := &findings[i]
		byRule[f.RuleID]++
		if f.Sev() == finding.SeverityError {
			errs++
		} else {
			warns++
		}
		fmt.Print(f.Render(fset))
	}

	fmt.Fprintln(os.Stderr, "\n-------- coverage --------")
	fmt.Fprintf(os.Stderr, "packages loaded:            %d\n", len(pkgs))
	fmt.Fprintf(os.Stderr, "packages with load errors:  %d  (unresolved deps -> possible under-count)\n", withErrs)
	fmt.Fprintln(os.Stderr, "-------- findings --------")
	for _, id := range sortedKeys(byRule) {
		fmt.Fprintf(os.Stderr, "  %-24s %d\n", id, byRule[id])
	}
	fmt.Fprintf(os.Stderr, "  %-24s %d error, %d warning\n", "TOTAL", errs, warns)

	if errs > 0 {
		return 1
	}
	return 0
}

func sortedKeys(m map[string]int) []string {
	ks := make([]string, 0, len(m))
	for k := range m {
		ks = append(ks, k)
	}
	sort.Strings(ks)
	return ks
}

func fsetOf(pkgs []*packages.Package) *token.FileSet {
	for _, p := range pkgs {
		if p.Fset != nil {
			return p.Fset
		}
	}
	return token.NewFileSet()
}
