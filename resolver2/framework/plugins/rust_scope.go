package plugins

import (
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/repoutils"
	"github.com/winezer0/codeindex/resolver2/core"
	"github.com/winezer0/codeindex/resolver2/synth"
	"github.com/winezer0/parser/basetypes"
)

// NewRustScopeResolver 创建 Rust scope 层图级物化解析器。
// 返回一个 core.Resolver，在执行时通过应用 Rust 自身的 scoping 规则，
// 把通用 resolver 遗留为未解析的 Rust 调用边落到具体节点：
//
//  1. impl 块方法属主。`Foo::new()` 解析到定义在 `impl Foo { fn new(...) }` 中
//     的 `new` 方法。Rust 抽取器在调用边上把完整 scoped path 打上 Meta["rust_path"]
//     （"Foo::new"）；本 pass 读取限定符（"Foo"），把末尾段绑定到属主类型
//     （Node.Meta[basetypes.MetaReceiver]）为该限定符的方法。解析于 ast_resolved——receiver
//     类型在源码中具名，故该绑定在限定符的类型内结构上无歧义。
//
//  2. self / Self receiver。在 `impl Foo` 内部，`self.bar()` 和 `Self::new()`
//     解析到 Foo 的方法。调用方是携带 Meta[basetypes.MetaReceiver]="Foo" 的 Rust 方法节点，
//     故从调用方读取其外层 impl 类型，并把该调用绑定到该属主的方法。解析于
//     ast_resolved。
//
//  3. module-path。`crate::module::func()`、`super::func()`、`self::func()` 和
//     `module::func()` 解析到以路径末尾段命名的自由函数。Gortex 不把 Rust 模块树
//     建模为图节点，故该绑定将末尾段与调用方仓库内的自由函数匹配，优先同文件、
//     其次同目录候选。解析于 ast_inferred——模块前缀不会对照真实模块节点校验，
//     只用末尾名与局部性。
//
// local-shadows-import 优先级：在把 module-path 调用绑定到自由函数之前，本 pass
// 会检查调用方是否有同名参数（一个在 Rust 中会遮蔽同名已导入项的本地绑定）。若有，
// 该调用保持未解析，而非绑定到（被遮蔽的）导入目标。
//
// 本 pass 只会重写目标仍为 `UNRS::` 占位符的边，故它从不与通用 resolver
// 已落地的绑定冲突或覆盖；它严格只填补通用 pass 遗漏的残余。它是全量重算且幂等
// 的——每条候选边的目标在每次运行时都从其自身 Meta 重新计算，故对任一端点文件
// 重建索引后该边的解析保持稳定。graph.ReindexEdges 保持 out/in 桶一致。
//
// 歧义以保守方式解决：当多于一个候选匹配时，本 pass 跳过该边（宁可牺牲广度也要
// 零误报）。
//
// 不在范围内（留给通用 resolver、跨仓库 resolver 或后续工作）：跨仓库 Rust 调用、
// trait-bound / 泛型 receiver、完全限定的 `<T as Trait>::method` UFCS，以及把模块
// 路径对照真实模块树节点解析（当前只用末尾段 + 局部性）。
func NewRustScopeResolver() core.Resolver {
	return core.NewNamedResolver(synth.SynthRustScope, core.ResolverFunc(resolveRustScopeCalls))
}

// resolveRustScopeCalls 是 Rust 专用 scope 层的图级物化 pass。
// 返回本 pass 落到具体节点上的 Rust 调用边数量。
func resolveRustScopeCalls(g graph_store.Store) int {
	if g == nil {
		return 0
	}

	idx := buildRustScopeIndex(g)
	if idx == nil {
		return 0
	}

	resolved := 0
	var reindexBatch []graph_store.EdgeReindex

	// Collect candidate edges (still-unresolved Rust EdgeCalls) plus the
	// caller IDs we need to read receiver type / repo / params off, so
	// the per-edge node lookups collapse to one batch.
	type candEdge struct {
		edge *basetypes.Edge
	}
	var cands []candEdge
	fromIDs := make(map[string]struct{})
	for e := range g.EdgesByKind(basetypes.EdgeCalls) {
		if e == nil {
			continue
		}
		if !repoutils.IsUnresolvedTarget(e.To) {
			continue
		}
		if !rustScopeEdgeCandidate(e) {
			continue
		}
		cands = append(cands, candEdge{edge: e})
		if e.From != "" {
			fromIDs[e.From] = struct{}{}
		}
	}
	if len(cands) == 0 {
		return 0
	}

	fromList := make([]string, 0, len(fromIDs))
	for id := range fromIDs {
		fromList = append(fromList, id)
	}
	callerNodes := g.GetNodesByIDs(fromList)

	for _, c := range cands {
		e := c.edge
		caller := callerNodes[e.From]
		if caller == nil || caller.Language != "rust" {
			continue
		}
		targetID := idx.resolve(e, caller)
		if targetID == "" || targetID == e.To {
			continue
		}
		oldTo := e.To
		e.To = targetID
		e.Origin = idx.lastOrigin
		e.Confidence = idx.lastConfidence
		e.ConfidenceLabel = ""
		if e.Meta == nil {
			e.Meta = map[string]any{}
		}
		e.Meta["rust_resolution"] = idx.lastReason
		synth.Stamp(e, synth.SynthRustScope)
		reindexBatch = append(reindexBatch, graph_store.EdgeReindex{Edge: e, OldTo: oldTo})
		resolved++
	}

	if len(reindexBatch) > 0 {
		g.ReindexEdges(reindexBatch)
	}
	return resolved
}

// rustScopeEdgeCandidate reports whether an unresolved call edge is one
// this pass can attempt: a path call (Meta["rust_path"] set) or a
// self/Self selector call (Meta["rust_recv"] in {self, Self}). Every
// other selector call is left to the generic resolver's receiver-type
// cascade.
func rustScopeEdgeCandidate(e *basetypes.Edge) bool {
	if e.Meta == nil {
		return false
	}
	if p, _ := e.Meta["rust_path"].(string); strings.Contains(p, "::") {
		return true
	}
	if r, _ := e.Meta[basetypes.MetaRustRecv].(string); r == "self" || r == "Self" {
		return true
	}
	return false
}

// rustScopeIndex holds the per-repo method/function lookup tables this
// pass binds against. lastOrigin / lastConfidence / lastReason carry the
// provenance of the most recent resolve() call so the edge-rewrite loop
// can stamp it without resolve() returning a struct.
type rustScopeIndex struct {
	// methodsByOwner: (repo, ownerType) → method nodes of that type.
	methodsByOwner map[rustOwnerKey][]*basetypes.Node
	// freeFuncsByName: (repo, name) → free function nodes.
	freeFuncsByName map[rustNameKey][]*basetypes.Node
	// paramsByOwner: caller function/method ID → set of param names,
	// for local-shadows-import precedence.
	paramsByOwner map[string]map[string]struct{}

	lastOrigin     string
	lastConfidence float64
	lastReason     string
}

type rustOwnerKey struct {
	repo  string
	owner string
}

type rustNameKey struct {
	repo string
	name string
}

// buildRustScopeIndex walks the graph once and indexes Rust method
// owners, free functions, and caller params. Returns nil when the graph
// has no Rust methods or functions (the pass is a no-op for non-Rust
// graphs).
func buildRustScopeIndex(g graph_store.Store) *rustScopeIndex {
	idx := &rustScopeIndex{
		methodsByOwner:  map[rustOwnerKey][]*basetypes.Node{},
		freeFuncsByName: map[rustNameKey][]*basetypes.Node{},
		paramsByOwner:   map[string]map[string]struct{}{},
	}
	any := false
	for n := range g.NodesByKind(basetypes.KindMethod) {
		if n == nil || n.Language != "rust" {
			continue
		}
		owner := nodeReceiverType(n)
		if owner == "" {
			continue
		}
		idx.methodsByOwner[rustOwnerKey{repo: n.PkgName, owner: owner}] = append(
			idx.methodsByOwner[rustOwnerKey{repo: n.PkgName, owner: owner}], n)
		any = true
	}
	for n := range g.NodesByKind(basetypes.KindFunction) {
		if n == nil || n.Language != "rust" {
			continue
		}
		idx.freeFuncsByName[rustNameKey{repo: n.PkgName, name: n.Name}] = append(
			idx.freeFuncsByName[rustNameKey{repo: n.PkgName, name: n.Name}], n)
		any = true
	}
	if !any {
		return nil
	}
	// Params are read lazily-but-once: index every Rust param by its
	// enclosing function/method ID for the shadow check.
	for n := range g.NodesByKind(basetypes.KindParam) {
		if n == nil || n.Language != "rust" {
			continue
		}
		owner := enclosingFunctionForBinding(n.ID, g)
		if owner == "" {
			continue
		}
		set := idx.paramsByOwner[owner]
		if set == nil {
			set = map[string]struct{}{}
			idx.paramsByOwner[owner] = set
		}
		set[n.Name] = struct{}{}
	}
	return idx
}

// resolve returns the target node ID an unresolved Rust call edge should
// bind to, or "" when the call can't be resolved unambiguously. It also
// records the provenance (origin / confidence / reason) of a successful
// binding on the index for the caller to stamp.
func (idx *rustScopeIndex) resolve(e *basetypes.Edge, caller *basetypes.Node) string {
	repo := caller.PkgName

	// Selector self/Self call: bind to a method of the caller's owner
	// type. The caller is the enclosing impl method, so its receiver is
	// the impl type.
	if recv, _ := e.Meta[basetypes.MetaRustRecv].(string); recv == "self" || recv == "Self" {
		owner := nodeReceiverType(caller)
		if owner == "" {
			return ""
		}
		name := selectorCallName(e.To)
		if name == "" {
			return ""
		}
		if id := idx.uniqueMethod(repo, owner, name); id != "" {
			idx.set(basetypes.OriginASTResolved, 0.92, "self_receiver")
			return id
		}
		return ""
	}

	path, _ := e.Meta["rust_path"].(string)
	if !strings.Contains(path, "::") {
		return ""
	}
	segments := strings.Split(path, "::")
	last := segments[len(segments)-1]
	if last == "" {
		return ""
	}
	qualifier := segments[len(segments)-2]

	switch {
	case qualifier == "Self":
		// Self::method() — same binding as the self selector case.
		owner := nodeReceiverType(caller)
		if owner == "" {
			return ""
		}
		if id := idx.uniqueMethod(repo, owner, last); id != "" {
			idx.set(basetypes.OriginASTResolved, 0.92, "self_path")
			return id
		}
		return ""

	case isRustTypeName(qualifier):
		// Type::method() — bind to a method whose owner type is the
		// qualifier. The receiver type is named explicitly in source, so
		// this is structurally resolved within that type.
		if id := idx.uniqueMethod(repo, qualifier, last); id != "" {
			idx.set(basetypes.OriginASTResolved, 0.9, "impl_owner")
			return id
		}
		return ""

	default:
		// Module path: crate::/super::/self::/<module>::func(). Gortex
		// doesn't model the module tree, so bind the trailing segment to
		// a free function in the same repo, preferring locality. Skipped
		// when a same-named caller param shadows the import.
		if idx.callerShadows(e.From, last) {
			return ""
		}
		if id := idx.uniqueFreeFunc(repo, last, caller.FilePath); id != "" {
			idx.set(basetypes.OriginASTInferred, 0.75, "module_path")
			return id
		}
		return ""
	}
}

func (idx *rustScopeIndex) set(origin string, conf float64, reason string) {
	idx.lastOrigin = origin
	idx.lastConfidence = conf
	idx.lastReason = reason
}

// uniqueMethod returns the ID of the single method named `name` owned by
// (repo, owner), or "" when there is no match or the choice is
// ambiguous (more than one).
func (idx *rustScopeIndex) uniqueMethod(repo, owner, name string) string {
	cands := idx.methodsByOwner[rustOwnerKey{repo: repo, owner: owner}]
	var hit string
	for _, m := range cands {
		if m.Name != name {
			continue
		}
		if hit != "" && hit != m.ID {
			return "" // ambiguous
		}
		hit = m.ID
	}
	return hit
}

// uniqueFreeFunc returns the ID of a free function named `name` in repo,
// preferring a same-file candidate, then a same-directory candidate,
// then a unique candidate overall. Returns "" when nothing matches or
// the choice is ambiguous (more than one across different files with no
// locality tie-break).
func (idx *rustScopeIndex) uniqueFreeFunc(repo, name, callerFile string) string {
	cands := idx.freeFuncsByName[rustNameKey{repo: repo, name: name}]
	if len(cands) == 0 {
		return ""
	}
	if len(cands) == 1 {
		return cands[0].ID
	}
	callerDir := grpcParentDir(callerFile)
	var sameFile, sameDir []*basetypes.Node
	for _, f := range cands {
		if f.FilePath == callerFile {
			sameFile = append(sameFile, f)
		}
		if grpcParentDir(f.FilePath) == callerDir {
			sameDir = append(sameDir, f)
		}
	}
	if len(sameFile) == 1 {
		return sameFile[0].ID
	}
	if len(sameFile) == 0 && len(sameDir) == 1 {
		return sameDir[0].ID
	}
	return "" // ambiguous across files
}

// callerShadows reports whether the calling function/method declares a
// parameter named `name` — a local binding that shadows an import of
// the same identifier under Rust's name-resolution rules.
func (idx *rustScopeIndex) callerShadows(callerID, name string) bool {
	set := idx.paramsByOwner[callerID]
	if set == nil {
		return false
	}
	_, ok := set[name]
	return ok
}

// selectorCallName extracts the method name from a selector-call
// placeholder target. Handles both legacy format (name in the Name
// field of the encoded ToNode) and member-call format (name in the
// Method field).
func selectorCallName(to string) string {
	name := repoutils.UnresolvedName(to)
	if name != "" {
		name = strings.TrimPrefix(name, "*.")
		if i := strings.LastIndex(name, "."); i >= 0 {
			name = name[i+1:]
		}
		return name
	}
	// For unresolved member calls, the method name lives in the
	// ToNode's Method field (e.g. ...::[Method:bar]).
	if idx := strings.Index(to, "[Method:"); idx >= 0 {
		rest := to[idx+len("[Method:"):]
		if end := strings.IndexByte(rest, ']'); end >= 0 {
			return rest[:end]
		}
	}
	return ""
}

// isRustTypeName reports whether s looks like a Rust type path qualifier
// (UpperCamelCase) rather than a module/path keyword. Crate-relative
// keywords (crate/super/self) and lowercase module names are not types.
func isRustTypeName(s string) bool {
	switch s {
	case "", "crate", "super", "self", "Self":
		return false
	}
	c := s[0]
	return c >= 'A' && c <= 'Z'
}

// ── helpers relocated from the old resolver package ─────────────────

// nodeReceiverType extracts the receiver type from a method Node.
// 优先读取 TypeName 字段，其次 Meta[basetypes.MetaReceiver]。
func nodeReceiverType(n *basetypes.Node) string {
	if n.TypeName != "" {
		return n.TypeName
	}
	if n.Meta == nil {
		return ""
	}
	if rt, ok := n.Meta[basetypes.MetaReceiver].(string); ok {
		return rt
	}
	return ""
}

// enclosingFunctionForBinding finds the owner function/method ID for
// a param/local/closure/generic-param node by looking for an EdgeMemberOf
// or EdgeParamOf out-edge. If no owner edge is found, returns the id
// unchanged — the caller is likely already a function/method node.
func enclosingFunctionForBinding(id string, g graph_store.Store) string {
	for _, e := range g.GetOutEdges(id) {
		if e.Kind == basetypes.EdgeMemberOf || e.Kind == basetypes.EdgeParamOf {
			return e.To
		}
	}
	return id
}
