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

package loader

import (
	"os"
	"path/filepath"
	"testing"
)

// TestLoadSelf loads a dependency-free fixture (no cadence dependency) and
// confirms full type information is present.
func TestLoadSelf(t *testing.T) {
	pkgs, err := LoadGOPATH("../../testdata", "cases/plain")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(pkgs) == 0 {
		t.Fatal("no packages loaded")
	}
	want := "cases/plain"
	var found bool
	for _, p := range pkgs {
		if p.Types == nil || p.TypesInfo == nil {
			t.Errorf("package %s missing type info", p.PkgPath)
		}
		if p.PkgPath == want {
			found = true
		}
	}
	if !found {
		t.Errorf("did not load %s", want)
	}
}

// TestLoadCadenceCase confirms a testdata package importing the (stubbed)
// cadence module type-checks with deps resolved from the GOPATH testdata tree.
func TestLoadCadenceCase(t *testing.T) {
	pkgs, err := LoadGOPATH("../../testdata", "cases/basicwf")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(pkgs) != 1 {
		t.Fatalf("want 1 root package, got %d", len(pkgs))
	}
	if pkgs[0].Types == nil {
		t.Fatal("basicwf missing type info")
	}
}

// TestLoadGOPATHBestEffortClean confirms the best-effort GOPATH loader returns
// zero error-packages when everything resolves (a fully type-checkable case).
func TestLoadGOPATHBestEffortClean(t *testing.T) {
	pkgs, withErrs, err := LoadGOPATHBestEffort([]string{"../../testdata"}, "cases/basicwf")
	if err != nil {
		t.Fatalf("LoadGOPATHBestEffort: %v", err)
	}
	if len(pkgs) != 1 {
		t.Fatalf("want 1 root package, got %d", len(pkgs))
	}
	if withErrs != 0 {
		t.Fatalf("want 0 packages with errors, got %d", withErrs)
	}
	if pkgs[0].Types == nil {
		t.Fatal("basicwf missing type info")
	}
}

// TestLoadGOPATHBestEffortTolerant confirms that an unresolvable import degrades
// to an error-package count rather than a hard failure — the property the
// cloud-migrator experiment relies on.
func TestLoadGOPATHBestEffortTolerant(t *testing.T) {
	root := t.TempDir()
	pkgDir := filepath.Join(root, "src", "broken")
	if err := os.MkdirAll(pkgDir, 0o755); err != nil {
		t.Fatal(err)
	}
	// Imports a package that exists nowhere on this GOPATH: it cannot type-check.
	src := "package broken\n\nimport _ \"does.not/exist\"\n"
	if err := os.WriteFile(filepath.Join(pkgDir, "broken.go"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}

	pkgs, withErrs, err := LoadGOPATHBestEffort([]string{root}, "broken")
	if err != nil {
		t.Fatalf("LoadGOPATHBestEffort should not hard-fail on a broken package: %v", err)
	}
	if len(pkgs) == 0 {
		t.Fatal("no packages loaded")
	}
	if withErrs == 0 {
		t.Fatal("want at least one package reported with errors, got 0")
	}
}
