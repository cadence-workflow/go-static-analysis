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

package versiongate

// This file is in `package versiongate` (not versiongate_test) so it can call
// the unexported renderNode directly. The property it asserts is about the
// renderer itself, so going through DebugDump and parsing its output back would
// test the parser as much as the thing under test.

import (
	"os"
	"strings"
	"testing"

	"github.com/cadence-workflow/go-static-analysis/internal/loader"
	"github.com/cadence-workflow/go-static-analysis/internal/skeleton"
)

// TestMain lives in corpus_test.go (package versiongate_test). A test binary
// may only define one, and both packages link into the same binary, so this
// file must not declare its own -- it relies on that one to install the Go SDK.

// fixtureNames lists the paired fixtures under testdata/src/cases/versiongate.
//
// It is read from disk rather than hardcoded. corpus_test.go owns the canonical
// list, but lives in the external test package and cannot be imported from here,
// and a second hand-maintained copy would silently stop covering fixtures added
// later -- the invariant below would keep passing while testing less. The
// directory cannot drift from itself.
func fixtureNames(t *testing.T) []string {
	t.Helper()
	const dir = "../../testdata/src/cases/versiongate"
	ents, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read fixture dir %s: %v", dir, err)
	}
	var out []string
	for _, e := range ents {
		if e.IsDir() {
			out = append(out, e.Name())
		}
	}
	if len(out) == 0 {
		t.Fatalf("no fixtures found under %s", dir)
	}
	return out
}

type treePair struct {
	old, new *skeleton.DecisionSkeleton
	oldDump  string
	newDump  string
}

// loadTrees extracts and normalizes both revisions of a fixture exactly the way
// Diagnose does, then renders each entry workflow's tree.
func loadTrees(t *testing.T, name string) map[string]*treePair {
	t.Helper()
	base := "cases/versiongate/" + name
	oldPkgs, err := loader.LoadGOPATH("../../testdata", base+"/old")
	if err != nil {
		t.Fatalf("load old %s: %v", name, err)
	}
	newPkgs, err := loader.LoadGOPATH("../../testdata", base+"/new")
	if err != nil {
		t.Fatalf("load new %s: %v", name, err)
	}
	oldRes, oldDeclInfo, err := indexRevision(loader.Sources(oldPkgs))
	if err != nil {
		t.Fatalf("index old %s: %v", name, err)
	}
	newRes, newDeclInfo, err := indexRevision(loader.Sources(newPkgs))
	if err != nil {
		t.Fatalf("index new %s: %v", name, err)
	}
	oldRoot := "cases/versiongate/" + name + "/old"
	newRoot := "cases/versiongate/" + name + "/new"
	oldByKey := normalizeSkels(skeleton.Extract(oldRes, oldDeclInfo), oldRoot)
	newByKey := normalizeSkels(skeleton.Extract(newRes, newDeclInfo), newRoot)

	out := map[string]*treePair{}
	for key, newSk := range newByKey {
		oldSk, ok := oldByKey[key]
		if !ok || newSk == nil || oldSk == nil {
			continue // unmatched workflow: nothing to compare
		}
		var ob, nb strings.Builder
		renderNode(&ob, oldSk.Root, 1)
		renderNode(&nb, newSk.Root, 1)
		out[key] = &treePair{old: oldSk, new: newSk, oldDump: ob.String(), newDump: nb.String()}
	}
	return out
}

// TestDumpEqualityImpliesNoDeltas is the guard for the defect class this file
// exists to prevent: the debug renderer must show the tree the differ walks.
//
// When renderNode filtered nodes that Diff still compared, two revisions could
// dump byte-identical trees while Diff reported deltas between them -- which is
// what made a phantom finding impossible to diagnose from the tool built to
// diagnose it. Asserting the implication over every corpus fixture keeps the
// renderer and the differ from drifting apart again.
//
// The converse is deliberately NOT asserted: differing dumps with zero deltas is
// legitimate, because positions and CondKey render while the differ ignores them.
func TestDumpEqualityImpliesNoDeltas(t *testing.T) {
	for _, name := range fixtureNames(t) {
		t.Run(name, func(t *testing.T) {
			for wf, pair := range loadTrees(t, name) {
				if pair.oldDump != pair.newDump {
					continue // dumps differ: the implication says nothing
				}
				if got := Diff(pair.old, pair.new); len(got) != 0 {
					t.Errorf("%s/%s: dumps identical but Diff returned %d delta(s): %+v\n--- tree ---\n%s",
						name, wf, len(got), got, pair.oldDump)
				}
			}
		})
	}
}

// TestRenderNodeShowsDecisionFreeControlFlowIsPruned pins the other half of the
// contract: renderNode applies no filter of its own, so a decision-free `if`
// is absent from the dump because skeleton.Prune removed it from the tree -- not
// because the renderer hid it. If pruning regresses, this fails rather than
// silently restoring the old divergence.
func TestRenderNodeShowsDecisionFreeControlFlowIsPruned(t *testing.T) {
	tests := []struct {
		name       string
		node       *skeleton.Node
		wantInDump []string
		wantAbsent []string
	}{
		{
			name: "decision-free if is absent after pruning",
			node: skeleton.Prune(&skeleton.Node{Kind: skeleton.NodeSeq, Children: []*skeleton.Node{
				{Kind: skeleton.NodeIf, Children: []*skeleton.Node{{Kind: skeleton.NodeSeq}}},
			}}),
			wantInDump: []string{"SEQ"},
			wantAbsent: []string{"IF"},
		},
		{
			name: "decision-free seq is rendered: the renderer filters nothing",
			node: skeleton.Prune(&skeleton.Node{Kind: skeleton.NodeSeq, Children: []*skeleton.Node{
				{Kind: skeleton.NodeSeq},
			}}),
			wantInDump: []string{"SEQ\n    SEQ"},
			wantAbsent: nil,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var b strings.Builder
			renderNode(&b, tt.node, 1)
			got := b.String()
			for _, want := range tt.wantInDump {
				if !strings.Contains(got, want) {
					t.Errorf("dump missing %q; got:\n%s", want, got)
				}
			}
			for _, absent := range tt.wantAbsent {
				if strings.Contains(got, absent) {
					t.Errorf("dump unexpectedly contains %q; got:\n%s", absent, got)
				}
			}
		})
	}
}
