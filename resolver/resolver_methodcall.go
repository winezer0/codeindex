package resolver

import (
	"path/filepath"

	"github.com/winezer0/codeindex/resolver/core"
	"github.com/winezer0/parser/basetypes"
)

func (r *Resolver) resolveMethodCall(e *basetypes.Edge, methodName string, stats *ResolveStats) {
	// Same-repo gate first: the per-repo Resolver never resolves a
	// method call across a repo boundary by name. A cross-repo method
	// call is left unresolved for CrossRepoResolver, which carries the
	// import-reachability + workspace-boundary evidence.
	rawCandidates := r.cachedFindNodesByNameInRepo(methodName, r.callerPkgName(e))
	if len(rawCandidates) == 0 {
		if r.applyBuiltinIfKnown(e, methodName, stats) {
			return
		}
		stats.Unresolved++
		return
	}

	// Pass 0: import-reachability filter. Drop candidates whose package
	// the caller's file does not import (or sit in). This collapses
	// most cross-package name collisions before any later pass has to
	// guess. The filter is conservative — when the index is missing or
	// would empty the list, the original candidates pass through.
	candidates := r.filterByReachability(e.SourceFile, rawCandidates)

	// Per-language scope rule lands binding when its evidence is
	// strong (C static / C++ namespace + ADL / Java enclosing class /
	// PHP parent::/self::/namespace). Empty return falls through to
	// the existing receiver-type cascade unchanged.
	if pick := r.preferScopeCandidate(e, methodName, candidates); pick != nil {
		e.To = pick.ID
		e.Origin = basetypes.OriginASTResolved
		e.Confidence = 0.92
		if e.Meta == nil {
			e.Meta = map[string]any{}
		}
		e.Meta["resolution"] = "scope"
		stats.Resolved++
		return
	}

	callerDir := filepath.Dir(e.SourceFile)
	receiverType := edgeReceiverType(e)

	// If we have a type hint, try exact type match first.
	if receiverType != "" {
		// Pass 1: same-directory + exact type match (highest confidence).
		filterSameDirType := core.CandidateFilter{
			Kinds:     map[basetypes.NodeKind]struct{}{basetypes.KindMethod: {}},
			DirPrefix: callerDir,
			Predicate: func(n *basetypes.Node) bool { return nodeReceiverType(n) == receiverType },
		}
		if c := core.FirstCandidate(candidates, filterSameDirType); c != nil {
			e.To = c.ID
			e.Confidence = 0.95
			stats.Resolved++
			return
		}
		// Pass 2: exact type match, any directory.
		filterType := core.CandidateFilter{
			Kinds:     map[basetypes.NodeKind]struct{}{basetypes.KindMethod: {}},
			Predicate: func(n *basetypes.Node) bool { return nodeReceiverType(n) == receiverType },
		}
		if c := core.FirstCandidate(candidates, filterType); c != nil {
			e.To = c.ID
			e.Confidence = 0.85
			stats.Resolved++
			return
		}
		// Pass 2b: DI useClass binding. When receiver_type is an
		// abstract/base class that has no method of this name (Passes
		// 1 and 2 found nothing), look for a `provides_for: <type>`
		// edge in the graph — that tells us which concrete class a
		// @Module has bound this abstract to. Prefer candidate methods
		// on that concrete.
		if bound := r.boundImplsFor(receiverType); len(bound) > 0 {
			for _, c := range candidates {
				if c.Kind != basetypes.KindMethod {
					continue
				}
				recv := nodeReceiverType(c)
				if _, ok := bound[recv]; !ok {
					continue
				}
				e.To = c.ID
				e.Confidence = 0.9
				if e.Meta == nil {
					e.Meta = map[string]any{}
				}
				e.Meta["resolution"] = "useClass_binding"
				stats.Resolved++
				return
			}
		}
	}

	// Fallback: infer receiver type from the caller node.
	callerNode := r.cachedGetNode(e.From)
	if callerNode != nil && callerNode.Kind == basetypes.KindMethod {
		callerRecv := nodeReceiverType(callerNode)
		if callerRecv != "" {
			// Same receiver type + same directory = very high confidence.
			filter := core.CandidateFilter{
				Kinds:     map[basetypes.NodeKind]struct{}{basetypes.KindMethod: {}},
				DirPrefix: callerDir,
				Predicate: func(n *basetypes.Node) bool { return nodeReceiverType(n) == callerRecv },
			}
			if c := core.FirstCandidate(candidates, filter); c != nil {
				e.To = c.ID
				e.Confidence = 0.9
				stats.Resolved++
				return
			}
			// Same receiver type, any directory.
			filter = core.CandidateFilter{
				Kinds:     map[basetypes.NodeKind]struct{}{basetypes.KindMethod: {}},
				Predicate: func(n *basetypes.Node) bool { return nodeReceiverType(n) == callerRecv },
			}
			if c := core.FirstCandidate(candidates, filter); c != nil {
				e.To = c.ID
				e.Confidence = 0.8
				stats.Resolved++
				return
			}
		}
	}

	// Locality fallback: collect candidates by category.
	var sameDirMethod, sameDirFunc, anyMethod, anyFunc *basetypes.Node
	methodCount := 0
	for _, c := range candidates {
		switch c.Kind {
		case basetypes.KindMethod:
			methodCount++
			if filepath.Dir(c.FilePath) == callerDir && sameDirMethod == nil {
				sameDirMethod = c
			}
			if anyMethod == nil {
				anyMethod = c
			}
		case basetypes.KindFunction:
			if filepath.Dir(c.FilePath) == callerDir && sameDirFunc == nil {
				sameDirFunc = c
			}
			if anyFunc == nil {
				anyFunc = c
			}
		}
	}

	// Interface-dispatch annotation: when the receiver type names a
	// graph interface and multiple reachable methods of this name
	// exist, every candidate is a legal runtime target.
	if methodCount > 1 && r.receiverIsInterface(receiverType) {
		if e.Meta == nil {
			e.Meta = map[string]any{}
		}
		e.Meta["dispatch"] = "interface"
		e.Origin = basetypes.OriginLSPDispatch
	}

	if sameDirMethod != nil {
		e.To = sameDirMethod.ID
		stats.Resolved++
		return
	}
	if anyMethod != nil {
		e.To = anyMethod.ID
		stats.Resolved++
		return
	}
	if sameDirFunc != nil {
		e.To = sameDirFunc.ID
		stats.Resolved++
		return
	}
	if anyFunc != nil {
		e.To = anyFunc.ID
		stats.Resolved++
		return
	}

	// Name matched something, but not in a way we accepted.
	if r.applyBuiltinIfKnown(e, methodName, stats) {
		return
	}
	stats.Unresolved++
}

// receiverIsInterface returns true when the named receiver type
// resolves to a graph node of kind interface. Used by the locality
// fallback to recognise interface-dispatch ambiguity rather than
// treat it as a single-target resolution. Empty receiver type returns
// false.
func (r *Resolver) receiverIsInterface(receiverType string) bool {
	if receiverType == "" {
		return false
	}
	for _, n := range r.cachedFindNodesByName(receiverType) {
		if n.Kind == basetypes.KindInterface {
			return true
		}
	}
	return false
}

// filterByReachability narrows candidates to those whose defining file
// sits in a package reachable from the caller file. "Reachable" means:
// (a) same directory as the caller (same package), or (b) directory of
// a file imported via EdgeImports. Returns the original list when the
// reachability index is unavailable (e.g. resolveEdge invoked outside
// a Resolve* pass) or when no candidate is reachable — better to keep
// candidates and let downstream passes handle them than to drop the
// edge in cases where the index is incomplete.
func (r *Resolver) filterByReachability(callerFileID string, candidates []*basetypes.Node) []*basetypes.Node {
	if r.reachableDirsByFile == nil || callerFileID == "" {
		return candidates
	}
	reachable, ok := r.reachableDirsByFile[callerFileID]
	if !ok || len(reachable) == 0 {
		return candidates
	}
	out := candidates[:0:0]
	for _, c := range candidates {
		if _, ok := reachable[filepath.Dir(c.FilePath)]; ok {
			out = append(out, c)
		}
	}
	if len(out) == 0 {
		return candidates
	}
	return out
}
