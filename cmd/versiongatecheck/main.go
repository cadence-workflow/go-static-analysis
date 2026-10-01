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

// Command versiongatecheck runs the Bucket 2 Cadence workflow version-gate
// checker: it compares two revisions of a workflow's source and flags
// decision-affecting changes that are missing a new workflow.GetVersion gate
// (which would break in-flight workflows on replay).
//
// Usage:
//
//	# strict (module) mode — two dirs holding the SAME package, one per
//	# revision; each must type-check completely, deps included:
//	versiongatecheck -old <dir> -new <dir>
//
//	# GOPATH best-effort mode — for code and historical revisions that cannot
//	# type-check standalone (generated code, unavailable dependencies):
//	versiongatecheck -gopath <overlay-roots> -old <oldGopathRoot> -new <newGopathRoot> \
//	    -pattern <import/path>
//
// Strict mode loads both dirs in module mode and fails on any type error, so it
// needs code that builds standalone; the corpus tests load their fixtures through
// GOPATH mode. GOPATH mode loads each revision with modules off, tolerating
// unresolved deps (an unresolved callee is simply not followed — a miss, never a
// false alarm), so it can run over two git revisions of a service checked out on
// disk. -old/-new are then each revision's GOPATH root (the dir containing src/),
// -gopath supplies extra roots shared by both (a hermetic go.uber.org/cadence stub
// overlay, which must win), and -pattern selects the import path(s) to analyze.
//
// The command is named versiongatecheck so the binary name does not collide
// with the versiongate package.
package main

import (
	"flag"
	"fmt"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/cadence-workflow/go-static-analysis/internal/domain"
	"github.com/cadence-workflow/go-static-analysis/internal/finding"
	"github.com/cadence-workflow/go-static-analysis/internal/loader"
	"github.com/cadence-workflow/go-static-analysis/internal/versiongate"
	"golang.org/x/tools/go/packages"
)

// analyze runs the differential core over already-loaded sources and reports it.
// It centralizes the -debug (tree dump) and -timing (phase breakdown) paths so
// Both load modes behave identically once loading is done. loadDur is the
// time the caller spent LOADING both revisions (parse + type-check), reported
// under -timing next to the analyzer's own phases so the split is visible.
func analyze(oldSrcs, newSrcs []domain.Source, opts versiongate.Options, fset *token.FileSet, debug, diff bool, filter string, timing bool, loadDur time.Duration) int {
	if diff {
		out, err := versiongate.DiffView(oldSrcs, newSrcs, opts, filter, useColor())
		if err != nil {
			fmt.Fprintf(os.Stderr, "versiongatecheck: diff view: %v\n", err)
			return exitError
		}
		fmt.Print(out)
		return exitClean
	}
	if debug {
		dump, err := versiongate.DebugDump(oldSrcs, newSrcs, opts, filter)
		if err != nil {
			fmt.Fprintf(os.Stderr, "versiongatecheck: debug dump: %v\n", err)
			return exitError
		}
		fmt.Print(dump)
		return exitClean
	}
	findings, t, err := versiongate.DiagnoseTimed(oldSrcs, newSrcs, opts)
	if err != nil {
		fmt.Fprintf(os.Stderr, "versiongatecheck: %v\n", err)
		return exitError
	}
	if timing {
		total := loadDur + t.Index + t.Extract + t.Diff
		fmt.Fprintf(os.Stderr,
			"timing: load=%s | index=%s tree-extract=%s diff=%s | total=%s (loading is %.0f%% of it)\n",
			loadDur.Round(time.Millisecond), t.Index.Round(time.Millisecond),
			t.Extract.Round(time.Millisecond), t.Diff.Round(time.Millisecond),
			total.Round(time.Millisecond), 100*float64(loadDur)/float64(total))
	}
	return report(findings, fset)
}

// useColor reports whether to emit ANSI color: honored when stdout is a terminal
// and NO_COLOR is unset, or forced on via FORCE_COLOR (e.g. when piping to less -R).
func useColor() bool {
	if os.Getenv("FORCE_COLOR") != "" {
		return true
	}
	if os.Getenv("NO_COLOR") != "" {
		return false
	}
	fi, err := os.Stdout.Stat()
	return err == nil && fi.Mode()&os.ModeCharDevice != 0
}

// Exit codes. 3 (UNEVALUABLE) is specific to GOPATH mode: the load itself
// succeeded but matched no analyzable source in one/both revisions, so there is
// nothing to diff — distinct from a clean run (0) and from a hard error (2). A
// corpus harness uses it to separate "analyzer ran and was quiet" from "we
// could not analyze this commit at all".
const (
	exitClean       = 0
	exitFindings    = 1
	exitError       = 2
	exitUnevaluable = 3
)

func main() {
	oldDir := flag.String("old", "", "OLD revision: source dir (strict mode) or GOPATH root (with -gopath). Required.")
	newDir := flag.String("new", "", "NEW revision: source dir (strict mode) or GOPATH root (with -gopath). Required.")
	gopath := flag.String("gopath", "", "enable GOPATH best-effort mode: OS-pathlist of EXTRA gopath roots shared by "+
		"both revisions (e.g. a go.uber.org/cadence stub overlay, prepended so it wins). Requires -pattern.")
	pattern := flag.String("pattern", "", "comma-separated import-path pattern(s) to analyze in GOPATH mode. Required with -gopath.")
	debug := flag.Bool("debug", false, "instead of classifying, dump the OLD/NEW decision-skeleton trees and raw "+
		"deltas for matched entry workflows (diagnostic: tells a real no-finding from a loading gap).")
	diff := flag.Bool("diff", false, "instead of the full findings, print a compact colorized per-workflow list of "+
		"ONLY the changed decisions (+added/-removed/~changed), each tagged gated/UNGATED with file:line.")
	filter := flag.String("filter", "", "with -debug/-diff, only show entry workflows whose qualified name contains this substring.")
	timing := flag.Bool("timing", false, "print per-phase wall-clock timings to stderr (load / index / tree-extract / diff).")
	flag.Usage = func() {
		fmt.Fprintln(os.Stderr, "Usage:")
		fmt.Fprintln(os.Stderr, "  versiongatecheck -old <dir> -new <dir>                         (strict/module mode)")
		fmt.Fprintln(os.Stderr, "  versiongatecheck -gopath <roots> -old <root> -new <root> -pattern <import/path>  (best-effort)")
		fmt.Fprintln(os.Stderr, "\nCompares two revisions of workflow code and flags decision changes")
		fmt.Fprintln(os.Stderr, "that need a new workflow.GetVersion gate but don't have one.")
		fmt.Fprintln(os.Stderr, "\nFlags:")
		flag.PrintDefaults()
	}
	flag.Parse()

	if *oldDir == "" || *newDir == "" {
		flag.Usage()
		os.Exit(exitError)
	}

	if *gopath != "" {
		os.Exit(runGOPATH(filepath.SplitList(*gopath), *oldDir, *newDir, splitComma(*pattern), *debug, *diff, *filter, *timing))
	}
	os.Exit(run(*oldDir, *newDir))
}

// run loads both revisions in strict module mode, diffs them, prints findings,
// and returns the process exit code. It fails (exitError) if either revision has
// any load/type error — the hermetic path used by the corpus tests.
func run(oldDir, newDir string) int {
	oldPkgs, err := loader.Load(oldDir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "versiongatecheck: loading old revision %q: %v\n", oldDir, err)
		return exitError
	}
	newPkgs, err := loader.Load(newDir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "versiongatecheck: loading new revision %q: %v\n", newDir, err)
		return exitError
	}

	// OldRoot/NewRoot strip each revision's import-path prefix so the SAME
	// workflow lines up across two directories that necessarily have different
	// import paths (…/old vs …/new). Under real git both revisions share the
	// module path, so these would be equal and matching is automatic.
	opts := versiongate.Options{
		OldRoot: rootPath(oldPkgs),
		NewRoot: rootPath(newPkgs),
	}

	findings, err := versiongate.Diagnose(loader.Sources(oldPkgs), loader.Sources(newPkgs), opts)
	if err != nil {
		fmt.Fprintf(os.Stderr, "versiongatecheck: %v\n", err)
		return exitError
	}
	return report(findings, fsetOf(newPkgs))
}

// runGOPATH loads both revisions in GOPATH best-effort mode (modules off,
// tolerating unresolved deps) and diffs them. -old/-new are each revision's
// GOPATH root; extraRoots are prepended (shared overlay, e.g. the cadence stub).
//
// Because loading is best-effort, results are a LOWER BOUND: an unresolved
// callee is not followed (under-count), and if the Cadence SDK identities do not
// resolve, no workflow seeds are found and the run looks "clean" without having
// truly analyzed anything. runGOPATH therefore prints a coverage line to stderr
// (package syntax counts, per-package error count, and whether any loaded NEW
// package imports the Cadence SDK) so a caller can tell an informed no-finding
// from a blind one. When the pattern matches no source with syntax in a
// revision, there is nothing to diff and it returns exitUnevaluable.
func runGOPATH(extraRoots []string, oldRoot, newRoot string, patterns []string, debug, diff bool, filter string, timing bool) int {
	if len(patterns) == 0 {
		fmt.Fprintln(os.Stderr, "versiongatecheck: -pattern is required with -gopath")
		return exitError
	}
	oldRoots := append(append([]string{}, extraRoots...), oldRoot)
	newRoots := append(append([]string{}, extraRoots...), newRoot)

	loadStart := time.Now()
	oldPkgs, oldErrs, err := loader.LoadGOPATHBestEffort(oldRoots, patterns...)
	if err != nil {
		fmt.Fprintf(os.Stderr, "versiongatecheck: loading old revision: %v\n", err)
		return exitError
	}
	newPkgs, newErrs, err := loader.LoadGOPATHBestEffort(newRoots, patterns...)
	if err != nil {
		fmt.Fprintf(os.Stderr, "versiongatecheck: loading new revision: %v\n", err)
		return exitError
	}
	loadDur := time.Since(loadStart)

	oldSyn, newSyn := syntaxCount(oldPkgs), syntaxCount(newPkgs)
	fmt.Fprintf(os.Stderr,
		"coverage: old syntax=%d/%d pkgs (errs=%d); new syntax=%d/%d pkgs (errs=%d); cadenceImport=%t\n",
		oldSyn, len(oldPkgs), oldErrs, newSyn, len(newPkgs), newErrs, importsCadence(newPkgs))

	if oldSyn == 0 || newSyn == 0 {
		fmt.Fprintln(os.Stderr, "versiongatecheck: UNEVALUABLE - pattern matched no analyzable source "+
			"in one or both revisions (e.g. brand-new package with no old revision, or path not present)")
		return exitUnevaluable
	}

	opts := versiongate.Options{
		OldRoot: rootPath(oldPkgs),
		NewRoot: rootPath(newPkgs),
	}
	// Note: in GOPATH best-effort mode a cross-package target that doesn't resolve
	// renders as an anonymous decision (empty target) in the tree — that is a
	// loading limit, not a missing decision.
	return analyze(loader.Sources(oldPkgs), loader.Sources(newPkgs), opts, fsetOf(newPkgs), debug, diff, filter, timing, loadDur)
}

// report prints findings and returns the exit code: exitFindings when any
// error-severity finding is present, else exitClean.
func report(findings []finding.Finding, fset *token.FileSet) int {
	if len(findings) == 0 {
		fmt.Println("No version-gate issues found.")
		return exitClean
	}

	fmt.Print(versiongate.Render(findings, fset))

	errs, warns := 0, 0
	for i := range findings {
		if findings[i].Sev() == finding.SeverityError {
			errs++
		} else {
			warns++
		}
	}
	fmt.Fprintf(os.Stderr, "\n%d issue(s): %d error, %d warning\n", len(findings), errs, warns)
	if errs > 0 {
		return exitFindings
	}
	return exitClean
}

// rootPath returns the shortest package import path among the loaded packages —
// the import path of the directory the user pointed at. Stripping it normalizes
// every workflow/decision identity to a path relative to that root, so old and
// new align regardless of where each revision lives on disk.
func rootPath(pkgs []*packages.Package) string {
	root := ""
	for _, p := range pkgs {
		if p.PkgPath == "" {
			continue
		}
		if root == "" || len(p.PkgPath) < len(root) {
			root = p.PkgPath
		}
	}
	return root
}

// fsetOf returns a FileSet for rendering positions. Findings anchor on the NEW
// revision, and packages.Load shares one FileSet across a single load call, so
// any loaded package's Fset resolves every NEW position.
func fsetOf(pkgs []*packages.Package) *token.FileSet {
	for _, p := range pkgs {
		if p.Fset != nil {
			return p.Fset
		}
	}
	return token.NewFileSet()
}

// syntaxCount reports how many loaded packages actually parsed to an AST. In
// best-effort mode a package with unresolved imports still parses (syntax > 0);
// only a package whose path was not found on disk contributes no syntax. Zero
// across a revision means there was nothing to analyze.
func syntaxCount(pkgs []*packages.Package) int {
	n := 0
	for _, p := range pkgs {
		if len(p.Syntax) > 0 {
			n++
		}
	}
	return n
}

// importsCadence reports whether any loaded package imports the Cadence SDK.
// When false, no workflow seeds can be recognized, so a "no findings" result is
// blind (a load gap) rather than a confirmed-safe change — the caller should
// treat it accordingly.
func importsCadence(pkgs []*packages.Package) bool {
	for _, p := range pkgs {
		for imp := range p.Imports {
			if strings.Contains(imp, "go.uber.org/cadence") {
				return true
			}
		}
	}
	return false
}

// splitComma splits a comma-separated flag value into trimmed, non-empty parts.
func splitComma(s string) []string {
	var out []string
	for _, x := range strings.Split(s, ",") {
		if x = strings.TrimSpace(x); x != "" {
			out = append(out, x)
		}
	}
	return out
}
