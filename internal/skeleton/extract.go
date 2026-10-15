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

package skeleton

import (
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"strconv"

	"github.com/cadence-workflow/go-static-analysis/internal/cadenceids"
	"github.com/cadence-workflow/go-static-analysis/internal/domain"
	"github.com/cadence-workflow/go-static-analysis/internal/suppress"
	"golang.org/x/tools/go/types/typeutil"
)

// inlineFunc resolves a call to an in-domain helper and returns that helper's
// skeleton root, its qualified name, and whether it should be inlined. It is nil
// in intraprocedural (single-function) mode.
type inlineFunc func(call *ast.CallExpr, info *types.Info) (*Node, string, bool)

// extractor turns one function body into a decision-skeleton subtree.
type extractor struct {
	info   *types.Info
	inline inlineFunc // nil = do not inline helper calls
	// exempt marks func literals that must NOT be descended into: the arguments
	// of workflow.SideEffect/MutableSideEffect (whose body is the marker payload,
	// not a decision sequence) and of the activity/child-workflow boundaries
	// (whose body runs elsewhere). Rebuilt per function decl in body().
	exempt *suppress.ExemptSet
}

// ExtractDecl builds a workflow's decision skeleton from a single function decl
// WITHOUT interprocedural inlining. Helper calls are ignored. Intended for unit
// testing and as the per-function building block of Extract.
func ExtractDecl(decl *ast.FuncDecl, info *types.Info) *Node {
	return (&extractor{info: info}).body(decl)
}

func (e *extractor) body(decl *ast.FuncDecl) *Node {
	if decl == nil || decl.Body == nil {
		return &Node{Kind: NodeSeq}
	}
	// Built once per decl: BuildExemptSet re-walks the whole body, so it must not
	// be called from inside the per-statement scan.
	e.exempt = cadenceids.BuildExemptSet(decl, e.info, nil)
	return e.block(decl.Body, nil)
}

// block extracts one statement block, returning a NodeSeq whose children are the
// decisions found in b in source order; a nil b yields an empty NodeSeq.
//
// outer carries the gate variables bound in the ENCLOSING scope, and is nil at
// function entry (see body). Each entry maps the variable's types.Object to the
// GateInfo of the workflow.GetVersion call that bound it — change ID and the
// min/max supported versions — so that a `v := workflow.GetVersion(...)` at
// function level is still recognized by an `if v >= 1` nested several blocks
// deeper, which is the common idiom. The map is copied rather than shared so a
// binding made inside this block does not leak back out to the enclosing block's
// later statements. Keying on types.Object rather than name makes shadowing safe
// — an inner `v :=` is a distinct object.
func (e *extractor) block(b *ast.BlockStmt, outer map[types.Object]*GateInfo) *Node {
	seq := &Node{Kind: NodeSeq}
	if b == nil {
		return seq
	}
	seq.Pos = b.Pos()
	gateVars := copyGateVars(outer)
	for _, s := range b.List {
		e.stmt(s, seq, gateVars)
	}
	return seq
}

func (e *extractor) stmt(s ast.Stmt, seq *Node, gateVars map[types.Object]*GateInfo) {
	switch st := s.(type) {
	case *ast.AssignStmt:
		if e.recordGateAssign(st, gateVars) {
			return // gate-var binding; the gate node is emitted at the enclosing if/switch
		}
		e.exprCalls(st, seq, gateVars)
	case *ast.DeclStmt:
		if e.recordGateDecl(st, gateVars) {
			return
		}
		e.exprCalls(st, seq, gateVars)
	case *ast.IfStmt:
		e.simpleExprs(seq, gateVars, st.Init, st.Cond)
		seq.Children = append(seq.Children, e.ifStmt(st, gateVars))
	case *ast.ForStmt:
		e.simpleExprs(seq, gateVars, st.Init, st.Cond, st.Post)
		seq.Children = append(seq.Children, e.loop(st.Body, gateVars))
	case *ast.RangeStmt:
		e.simpleExprs(seq, gateVars, st.X)
		seq.Children = append(seq.Children, e.loop(st.Body, gateVars))
	case *ast.SwitchStmt:
		e.simpleExprs(seq, gateVars, st.Init, st.Tag)
		seq.Children = append(seq.Children, e.switchStmt(st, gateVars))
	case *ast.TypeSwitchStmt:
		e.simpleExprs(seq, gateVars, st.Init, st.Assign)
		seq.Children = append(seq.Children, e.switchBody(st.Body, gateVars))
	case *ast.SelectStmt:
		seq.Children = append(seq.Children, e.selectStmt(st, gateVars))
	case *ast.BlockStmt:
		seq.Children = append(seq.Children, e.block(st, gateVars))
	case *ast.LabeledStmt:
		e.stmt(st.Stmt, seq, gateVars)
	default:
		e.exprCalls(s, seq, gateVars)
	}
}

// simpleExprs scans the non-body expression parts of a compound statement — an
// if/for/switch/range/type-switch INIT, condition, post, tag, or ranged
// expression — for decision-emitting (or inlinable helper) calls, emitting them
// into seq. These parts execute in the enclosing sequence, before the structural
// node, so a decision there belongs in the sequence — not lost. This matters
// because the dominant Cadence idiom puts the decision in the if INIT:
//
//	if err := workflow.ExecuteActivity(ctx, a.DoThing, in).Get(ctx, &out); err != nil { ... }
//
// A GetVersion in an init (the gate-binding form `if v := workflow.GetVersion(...)`)
// is skipped by exprCalls just as elsewhere, so gate recognition is unaffected.
func (e *extractor) simpleExprs(seq *Node, gateVars map[types.Object]*GateInfo, parts ...ast.Node) {
	for _, p := range parts {
		if p == nil {
			continue
		}
		e.exprCalls(p, seq, gateVars)
	}
}

// exprCalls scans a "simple" statement's expressions (not descending into nested
// statement blocks — those are handled structurally) and emits a NodeDecision for
// each decision-emitting call, a NodeCall for each in-domain helper call when
// inlining is enabled, and a NodeClosure for each non-exempt func literal.
//
// A func literal's body is extracted STRUCTURALLY via e.block, not by letting
// ast.Inspect keep walking it — otherwise a GetVersion gate inside a closure
// would be flattened into loose decisions. Returning false after emitting the
// node is what keeps the body from being counted twice; nested literals are
// reached by the block -> stmt -> exprCalls recursion instead, once each.
//
// gateVars is threaded in so a gate variable captured from the enclosing scope
// resolves inside the closure. This works with no name-based reasoning: a
// captured variable is the SAME types.Object as the outer binding.
func (e *extractor) exprCalls(n ast.Node, seq *Node, gateVars map[types.Object]*GateInfo) {
	// Context for closureKey. ast.Inspect visits a node before its children, so
	// by the time a func literal is reached its enclosing assignment/spec has
	// been seen, and any call that takes it as an argument has already recorded
	// a key for it in argKey.
	//
	// argKey is a map rather than a "most recent CallExpr" variable on purpose:
	// in `AddFuture(workflow.NewTimer(ctx, d), func(f){...})` — a real corpus
	// shape — the nested call in argument 0 is visited between the outer call
	// and the literal, so a single variable would name the wrong call.
	var assign *ast.AssignStmt
	var spec *ast.ValueSpec
	argKey := map[*ast.FuncLit]string{}
	ast.Inspect(n, func(m ast.Node) bool {
		switch x := m.(type) {
		case *ast.AssignStmt:
			assign = x
		case *ast.ValueSpec:
			spec = x
		case *ast.FuncLit:
			if !e.exempt.Contains(x) {
				seq.Children = append(seq.Children, &Node{
					Kind:     NodeClosure,
					CallKey:  closureKey(x, assign, spec, argKey),
					Children: []*Node{e.block(x.Body, gateVars)},
					Pos:      x.Pos(),
				})
			}
			return false
		}
		call, ok := m.(*ast.CallExpr)
		if !ok {
			return true
		}
		if name := calleeSyntacticName(call.Fun); name != "" {
			for i, arg := range call.Args {
				if fl, ok := arg.(*ast.FuncLit); ok {
					argKey[fl] = name + "#" + strconv.Itoa(i)
				}
			}
		}
		d := cadenceids.ClassifyDecision(call, e.info)
		switch {
		case d.Op == cadenceids.OpGetVersion:
			// A GetVersion marker is handled structurally as a NodeGate, not as a
			// plain decision — skip it here.
		case d.Op != cadenceids.OpNone:
			dd := d
			seq.Children = append(seq.Children, &Node{Kind: NodeDecision, Decision: &dd, Pos: call.Pos()})
		case e.inline != nil:
			if root, key, ok := e.inline(call, e.info); ok {
				seq.Children = append(seq.Children, &Node{
					Kind:     NodeCall,
					CallKey:  key,
					Children: []*Node{root},
					Pos:      call.Pos(),
				})
			}
		}
		return true
	})
}

// closureKey names a func literal for cross-revision alignment. It must be
// position-INDEPENDENT (skeleton.go: positions are never compared across
// revisions), so it reads the literal's syntactic context:
//
//	handleDBEvent := func(...) {...}          -> "handleDBEvent"
//	var handleDBEvent = func(...) {...}       -> "handleDBEvent"
//	s.AddReceive(ch, func(c, more) {...})     -> "AddReceive#1"
//	workflow.Go(ctx, func(ctx) {...})         -> "Go#1"
//	defer func() {...}(), IIFEs, struct fields -> ""
//
// The call-site name is taken SYNTACTICALLY rather than via typeutil.Callee
// because workflow.Selector frequently fails to resolve on real corpus commits
// (partial type info under best-effort GOPATH loading), and the key must survive
// that — same reasoning as cadenceids.syntacticName.
//
// The anonymous "" fallback is deliberate rather than an ordinal (#0, #1, ...):
// an ordinal would shift every later key when one literal is inserted, breaking
// LCS matching. A uniform "" makes anonymous literals interchangeable and aligns
// them positionally, which is the "presence and order" semantics already chosen
// for SideEffect.
func closureKey(fl *ast.FuncLit, assign *ast.AssignStmt, spec *ast.ValueSpec, argKey map[*ast.FuncLit]string) string {
	if assign != nil {
		for i, rhs := range assign.Rhs {
			if rhs == ast.Expr(fl) && i < len(assign.Lhs) {
				if id, ok := assign.Lhs[i].(*ast.Ident); ok && id.Name != "_" {
					return id.Name
				}
			}
		}
	}
	if spec != nil {
		for i, v := range spec.Values {
			if v == ast.Expr(fl) && i < len(spec.Names) {
				if spec.Names[i].Name != "_" {
					return spec.Names[i].Name
				}
			}
		}
	}
	return argKey[fl]
}

// calleeSyntacticName returns the trailing identifier of a call's function
// expression ("AddReceive" from "s.AddReceive", "Go" from "workflow.Go").
func calleeSyntacticName(fun ast.Expr) string {
	switch f := fun.(type) {
	case *ast.Ident:
		return f.Name
	case *ast.SelectorExpr:
		return f.Sel.Name
	case *ast.ParenExpr:
		return calleeSyntacticName(f.X)
	case *ast.IndexExpr:
		return calleeSyntacticName(f.X)
	}
	return ""
}

func (e *extractor) loop(body *ast.BlockStmt, gateVars map[types.Object]*GateInfo) *Node {
	n := &Node{Kind: NodeFor, CondKey: "for"}
	if body != nil {
		n.Pos = body.Pos()
		n.Children = []*Node{e.block(body, gateVars)}
	}
	return n
}

func (e *extractor) ifStmt(s *ast.IfStmt, gateVars map[types.Object]*GateInfo) *Node {
	// A gate variable bound in this if's own init (`if v := GetVersion(...); v >= 1`)
	// is in scope for the condition AND for both branch bodies, so local is built once
	// here and threaded all the way down.
	local := copyGateVars(gateVars)
	if as, ok := s.Init.(*ast.AssignStmt); ok {
		e.recordGateAssign(as, local)
	}
	if gi, defIsThen, ok := e.versionCond(s.Cond, local); ok {
		gate := &Node{Kind: NodeGate, Gate: gi, Pos: s.Pos()}
		thenSeq := e.block(s.Body, local)
		elseSeq := e.elseSeq(s.Else, local)
		if defIsThen {
			gate.Children = []*Node{thenSeq, elseSeq}
		} else {
			gate.Children = []*Node{elseSeq, thenSeq}
		}
		return gate
	}
	n := &Node{Kind: NodeIf, CondKey: "if", Pos: s.Pos()}
	n.Children = []*Node{e.block(s.Body, local), e.elseSeq(s.Else, local)}
	return n
}

func (e *extractor) elseSeq(els ast.Stmt, gateVars map[types.Object]*GateInfo) *Node {
	switch el := els.(type) {
	case *ast.BlockStmt:
		return e.block(el, gateVars)
	case *ast.IfStmt:
		seq := &Node{Kind: NodeSeq, Pos: el.Pos()}
		seq.Children = append(seq.Children, e.ifStmt(el, gateVars))
		return seq
	default:
		return &Node{Kind: NodeSeq}
	}
}

func (e *extractor) switchStmt(st *ast.SwitchStmt, gateVars map[types.Object]*GateInfo) *Node {
	local := copyGateVars(gateVars)
	if as, ok := st.Init.(*ast.AssignStmt); ok {
		e.recordGateAssign(as, local)
	}
	var n *Node
	if gi := e.asVersionExpr(st.Tag, local); gi != nil {
		n = &Node{Kind: NodeGate, Gate: gi, Pos: st.Pos()}
	} else {
		n = &Node{Kind: NodeSwitch, CondKey: "switch", Pos: st.Pos()}
	}
	if st.Body != nil {
		for _, c := range st.Body.List {
			n.Children = append(n.Children, e.caseSeq(c, local))
		}
	}
	return n
}

func (e *extractor) switchBody(body *ast.BlockStmt, gateVars map[types.Object]*GateInfo) *Node {
	n := &Node{Kind: NodeSwitch, CondKey: "switch"}
	if body == nil {
		return n
	}
	n.Pos = body.Pos()
	for _, c := range body.List {
		n.Children = append(n.Children, e.caseSeq(c, gateVars))
	}
	return n
}

func (e *extractor) selectStmt(st *ast.SelectStmt, gateVars map[types.Object]*GateInfo) *Node {
	n := &Node{Kind: NodeSelect, CondKey: "select", Pos: st.Pos()}
	if st.Body != nil {
		for _, c := range st.Body.List {
			n.Children = append(n.Children, e.caseSeq(c, gateVars))
		}
	}
	return n
}

// caseSeq extracts one case/comm clause body as its own seq. Gate variables bound in
// the enclosing scope stay visible; bindings made inside the clause do not escape it.
func (e *extractor) caseSeq(c ast.Stmt, gateVars map[types.Object]*GateInfo) *Node {
	seq := &Node{Kind: NodeSeq, Pos: c.Pos()}
	gv := copyGateVars(gateVars)
	switch cc := c.(type) {
	case *ast.CaseClause:
		for _, s := range cc.Body {
			e.stmt(s, seq, gv)
		}
	case *ast.CommClause:
		for _, s := range cc.Body {
			e.stmt(s, seq, gv)
		}
	}
	return seq
}

// --- version-gate recognition -------------------------------------------------

// versionCond finds the version comparison inside an if condition and reports its
// GateInfo plus whether the THEN branch is the one in-flight (default-version)
// executions take.
//
// It looks through `&&` conjunctions: a branch guarded by `v >= 1 && enabled` runs only
// when the version comparison holds too, so executions replaying with
// v == DefaultVersion provably never enter it — which is all the version-gate rule
// needs. Note that with a compound condition the ELSE branch is entered whenever
// *either* conjunct is false, so it is not purely "the default-version branch"; it is
// still the branch every in-flight run takes, which is what preserves their recorded
// history.
//
// It deliberately does NOT look through `||` (with `v >= 1 || enabled` the branch can
// execute while the version comparison is false, so it gates nothing) and does not
// handle negation (`!(v >= 1)`).
func (e *extractor) versionCond(cond ast.Expr, local map[types.Object]*GateInfo) (*GateInfo, bool, bool) {
	switch x := cond.(type) {
	case *ast.ParenExpr:
		return e.versionCond(x.X, local)
	case *ast.BinaryExpr:
		if x.Op == token.LAND {
			// `a && b && c` parses left-nested, so recursing on both operands covers
			// a conjunction of any depth.
			if gi, defIsThen, ok := e.versionCond(x.X, local); ok {
				return gi, defIsThen, true
			}
			return e.versionCond(x.Y, local)
		}
		gi, op, k, ok := e.versionOperand(x, local)
		if !ok {
			return nil, false, false
		}
		return gi, defaultTakesThen(op, k), true
	}
	return nil, false, false
}

// defaultTakesThen reports whether an execution that received
// workflow.DefaultVersion (-1) enters the `then` branch of an if whose condition
// is the version comparison `v op k` (operands already normalized so the version
// value is the left operand). It evaluates the comparison at v = DefaultVersion,
// which is the only robust way to cover ==, !=, <, <=, >, >= and swapped operands.
func defaultTakesThen(op token.Token, k int64) bool {
	const def = -1 // workflow.DefaultVersion
	switch op {
	case token.EQL:
		return def == k
	case token.NEQ:
		return def != k
	case token.LSS:
		return def < k
	case token.LEQ:
		return def <= k
	case token.GTR:
		return def > k
	case token.GEQ:
		return def >= k
	}
	return false
}

// versionOperand finds which side of a comparison is the version value (a gate
// var or an inline GetVersion). It returns the GateInfo, the operator normalized
// so the version value is the left operand, and the integer constant on the other
// side. ok is false when neither side is a version value, or the other side is
// not an integer constant (a version gate is always compared to a constant).
func (e *extractor) versionOperand(bin *ast.BinaryExpr, local map[types.Object]*GateInfo) (*GateInfo, token.Token, int64, bool) {
	if gi := e.asVersionExpr(bin.X, local); gi != nil {
		if k, ok := intConstVal(bin.Y, e.info); ok {
			return gi, bin.Op, k, true
		}
		return nil, token.ILLEGAL, 0, false
	}
	if gi := e.asVersionExpr(bin.Y, local); gi != nil {
		if k, ok := intConstVal(bin.X, e.info); ok {
			return gi, mirrorOp(bin.Op), k, true
		}
		return nil, token.ILLEGAL, 0, false
	}
	return nil, token.ILLEGAL, 0, false
}

// mirrorOp swaps a comparison operator so that `k op v` is equivalent to
// `v mirrorOp(op) k`. EQL and NEQ are symmetric.
func mirrorOp(op token.Token) token.Token {
	switch op {
	case token.LSS:
		return token.GTR
	case token.LEQ:
		return token.GEQ
	case token.GTR:
		return token.LSS
	case token.GEQ:
		return token.LEQ
	default:
		return op
	}
}

// asVersionExpr returns the GateInfo if expr is a version value: a variable
// previously bound to GetVersion, or an inline GetVersion call.
func (e *extractor) asVersionExpr(expr ast.Expr, local map[types.Object]*GateInfo) *GateInfo {
	switch x := expr.(type) {
	case *ast.Ident:
		if obj := e.info.ObjectOf(x); obj != nil {
			if gi, ok := local[obj]; ok {
				return gi
			}
		}
	case *ast.CallExpr:
		if gv, ok := cadenceids.AsGetVersion(x, e.info); ok {
			return &GateInfo{ChangeID: gv.ChangeID, MinSupported: gv.MinSupported, MaxSupported: gv.MaxSupported}
		}
	}
	return nil
}

func (e *extractor) recordGateAssign(as *ast.AssignStmt, m map[types.Object]*GateInfo) bool {
	if len(as.Lhs) != 1 || len(as.Rhs) != 1 {
		return false
	}
	call, ok := as.Rhs[0].(*ast.CallExpr)
	if !ok {
		return false
	}
	gv, ok := cadenceids.AsGetVersion(call, e.info)
	if !ok {
		return false
	}
	id, ok := as.Lhs[0].(*ast.Ident)
	if !ok {
		return false
	}
	obj := e.info.ObjectOf(id)
	if obj == nil {
		return false
	}
	m[obj] = &GateInfo{ChangeID: gv.ChangeID, MinSupported: gv.MinSupported, MaxSupported: gv.MaxSupported}
	return true
}

func (e *extractor) recordGateDecl(st *ast.DeclStmt, m map[types.Object]*GateInfo) bool {
	gd, ok := st.Decl.(*ast.GenDecl)
	if !ok || gd.Tok != token.VAR {
		return false
	}
	recorded := false
	for _, spec := range gd.Specs {
		vs, ok := spec.(*ast.ValueSpec)
		if !ok || len(vs.Names) != 1 || len(vs.Values) != 1 {
			continue
		}
		call, ok := vs.Values[0].(*ast.CallExpr)
		if !ok {
			continue
		}
		gv, ok := cadenceids.AsGetVersion(call, e.info)
		if !ok {
			continue
		}
		if obj := e.info.ObjectOf(vs.Names[0]); obj != nil {
			m[obj] = &GateInfo{ChangeID: gv.ChangeID, MinSupported: gv.MinSupported, MaxSupported: gv.MaxSupported}
			recorded = true
		}
	}
	return recorded
}

// intConstVal folds expr to its integer value when it is a constant int
// expression (workflow.DefaultVersion folds to -1, named int consts fold too).
func intConstVal(expr ast.Expr, info *types.Info) (int64, bool) {
	tv, ok := info.Types[expr]
	if !ok || tv.Value == nil || tv.Value.Kind() != constant.Int {
		return 0, false
	}
	return constant.Int64Val(tv.Value)
}

func copyGateVars(m map[types.Object]*GateInfo) map[types.Object]*GateInfo {
	out := make(map[types.Object]*GateInfo, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

// --- interprocedural extraction ----------------------------------------------

type builder struct {
	res      *domain.Result
	declInfo map[*ast.FuncDecl]*types.Info
}

// Extract builds decision skeletons for every seed workflow in res, inlining the
// skeletons of in-domain helpers at their non-pruned call sites. declInfo maps
// each in-domain function's decl to the *types.Info it was type-checked in
// (built by the caller, since FuncNode does not carry its owning Info).
//
// Each tree is passed through Prune before it is returned, so decision-free
// control flow never reaches the cross-revision differ (see prune.go for why).
// ExtractDecl does NOT prune — it is the raw intraprocedural building block.
func Extract(res *domain.Result, declInfo map[*ast.FuncDecl]*types.Info) map[string]*DecisionSkeleton {
	b := &builder{res: res, declInfo: declInfo}
	out := map[string]*DecisionSkeleton{}
	for _, node := range res.DomainFuncs() {
		if !node.Seed {
			continue
		}
		key := cadenceids.QualifiedName(node.Fn)
		if key == "" {
			continue
		}
		root := Prune(b.skeletonOf(node.Fn, map[*types.Func]bool{node.Fn: true}))
		out[key] = &DecisionSkeleton{Workflow: key, Root: root, Fset: res.Fset}
	}
	return out
}

func (b *builder) skeletonOf(fn *types.Func, visiting map[*types.Func]bool) *Node {
	node := b.res.Nodes[fn]
	if node == nil || node.Decl == nil {
		return &Node{Kind: NodeSeq}
	}
	info := b.declInfo[node.Decl]
	if info == nil {
		return &Node{Kind: NodeSeq}
	}
	e := &extractor{info: info, inline: b.inliner(visiting)}
	return e.body(node.Decl)
}

func (b *builder) inliner(visiting map[*types.Func]bool) inlineFunc {
	return func(call *ast.CallExpr, info *types.Info) (*Node, string, bool) {
		callee, ok := typeutil.Callee(info, call).(*types.Func)
		if !ok {
			return nil, "", false
		}
		cn := b.res.Nodes[callee]
		if cn == nil || !cn.InDomain || cn.Decl == nil {
			return nil, "", false // only inline in-domain first-party helpers
		}
		key := cadenceids.QualifiedName(callee)
		if visiting[callee] {
			return &Node{Kind: NodeSeq}, key, true // recursion cutoff
		}
		visiting[callee] = true
		child := b.skeletonOf(callee, visiting)
		delete(visiting, callee)
		return child, key, true
	}
}
