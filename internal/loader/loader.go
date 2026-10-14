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

// Package loader wraps golang.org/x/tools/go/packages with the load mode the
// analyzer needs everywhere. Both the test suite and (later) both bucket
// binaries load code through here; bucket 2 calls Load twice (once per revision).
package loader

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/cadence-workflow/go-static-analysis/internal/domain"
	"golang.org/x/tools/go/packages"
)

// Mode is the packages.LoadMode required by the domain engine: full syntax and
// type information, plus dependencies so cross-package callees resolve.
const Mode = packages.NeedName |
	packages.NeedFiles |
	packages.NeedCompiledGoFiles |
	packages.NeedImports |
	packages.NeedDeps |
	packages.NeedTypes |
	packages.NeedSyntax |
	packages.NeedTypesInfo |
	packages.NeedModule

// Load loads the packages matching patterns (default "./...") rooted at dir.
// It returns an error if any package failed to type-check, so callers fail
// loudly rather than analyzing partial type information.
func Load(dir string, patterns ...string) ([]*packages.Package, error) {
	if len(patterns) == 0 {
		patterns = []string{"./..."}
	}
	cfg := &packages.Config{
		Mode:  Mode,
		Dir:   dir,
		Tests: false,
	}
	pkgs, err := packages.Load(cfg, patterns...)
	if err != nil {
		return nil, fmt.Errorf("packages.Load: %w", err)
	}
	if n := packages.PrintErrors(pkgs); n > 0 {
		return nil, fmt.Errorf("packages had %d load/type error(s)", n)
	}
	return pkgs, nil
}

// LoadBestEffort is like Load but does NOT fail when packages have load/type
// errors. It exists to run the analyzer against code that cannot be fully
// type-checked in isolation, where some dependencies (generated code, other
// modules) will not resolve.
//
// This is sound for our purpose: go/packages still populates Types/TypesInfo
// best-effort for everything it CAN resolve, so stdlib antipatterns (time.Now,
// go statements, map range, native channels) and the Cadence SDK identities
// (go.uber.org/cadence/... is a public module) still type-check. An unresolved
// cross-package callee simply yields a nil *types.Func from typeutil.Callee, so
// the domain closure does not descend into it — a MISS (under-count), never a
// false alarm. It returns the loaded packages plus the count of packages that
// had at least one error, so callers can report analysis coverage.
func LoadBestEffort(dir string, patterns ...string) ([]*packages.Package, int, error) {
	if len(patterns) == 0 {
		patterns = []string{"./..."}
	}
	cfg := &packages.Config{
		Mode:  Mode,
		Dir:   dir,
		Tests: false,
	}
	pkgs, err := packages.Load(cfg, patterns...)
	if err != nil {
		return nil, 0, fmt.Errorf("packages.Load: %w", err)
	}
	withErrs := 0
	for _, p := range pkgs {
		if len(p.Errors) > 0 {
			withErrs++
		}
	}
	return pkgs, withErrs, nil
}

// LoadGOPATH loads patterns from a GOPATH-style project tree rooted at
// gopathRoot (packages live under gopathRoot/src), in GOPATH mode with modules
// disabled. The corpus tests use it to load hermetic fixtures, resolving stubbed
// external packages (a fake go.uber.org/cadence) from gopathRoot/src.
// Like Load, it fails if any package has a load/type error.
func LoadGOPATH(gopathRoot string, patterns ...string) ([]*packages.Package, error) {
	abs, err := filepath.Abs(gopathRoot)
	if err != nil {
		return nil, fmt.Errorf("resolve gopath root: %w", err)
	}
	cfg := &packages.Config{
		Mode:  Mode,
		Dir:   abs,
		Tests: false,
		Env:   append(os.Environ(), "GOPATH="+abs, "GO111MODULE=off", "GOWORK=off"),
	}
	pkgs, err := packages.Load(cfg, patterns...)
	if err != nil {
		return nil, fmt.Errorf("packages.Load: %w", err)
	}
	if n := packages.PrintErrors(pkgs); n > 0 {
		return nil, fmt.Errorf("packages had %d load/type error(s)", n)
	}
	return pkgs, nil
}

// LoadGOPATHBestEffort is to LoadGOPATH what LoadBestEffort is to Load: it loads
// patterns from GOPATH-style trees in GOPATH mode (modules disabled) but does
// NOT fail when packages have load/type errors, returning the loaded packages
// plus the count that had at least one error.
//
// Pass multiple roots (joined with the OS path-list separator) so a small
// overlay providing a Cadence SDK stub can precede the source tree: in-tree
// dependencies resolve from the real tree, go.uber.org/cadence identities
// resolve from the overlay, and generated or unavailable dependencies stay
// unresolved. As in LoadBestEffort, an unresolved cross-package callee yields
// a nil *types.Func and is simply not followed — a miss (under-count), never
// a false alarm.
func LoadGOPATHBestEffort(gopathRoots []string, patterns ...string) ([]*packages.Package, int, error) {
	if len(gopathRoots) == 0 {
		return nil, 0, fmt.Errorf("no GOPATH roots given")
	}
	abs := make([]string, len(gopathRoots))
	for i, root := range gopathRoots {
		a, err := filepath.Abs(root)
		if err != nil {
			return nil, 0, fmt.Errorf("resolve gopath root %q: %w", root, err)
		}
		abs[i] = a
	}
	cfg := &packages.Config{
		Mode:  Mode,
		Dir:   abs[0],
		Tests: false,
		Env: append(os.Environ(),
			"GOPATH="+strings.Join(abs, string(os.PathListSeparator)),
			"GO111MODULE=off",
			"GOWORK=off",
		),
	}
	pkgs, err := packages.Load(cfg, patterns...)
	if err != nil {
		return nil, 0, fmt.Errorf("packages.Load: %w", err)
	}
	withErrs := 0
	for _, p := range pkgs {
		if len(p.Errors) > 0 {
			withErrs++
		}
	}
	return pkgs, withErrs, nil
}

// Sources adapts loaded packages into the domain engine's Source inputs.
func Sources(pkgs []*packages.Package) []domain.Source {
	out := make([]domain.Source, 0, len(pkgs))
	for _, p := range pkgs {
		out = append(out, domain.Source{
			Fset:  p.Fset,
			Files: p.Syntax,
			Info:  p.TypesInfo,
			Pkg:   p.Types,
		})
	}
	return out
}
