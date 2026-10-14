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
