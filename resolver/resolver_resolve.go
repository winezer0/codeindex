package resolver

import (
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/repoutils"
	"github.com/winezer0/codeindex/resolver/core"
	"github.com/winezer0/parser/basetypes"
)

// resolveIncomingLocked is the core of the reverse pass. Caller holds
// r.mu and has built the per-pass indexes. For each distinct
// referenceable symbol name defined in filePath it looks up the pending
// edges parked under that name's unresolved-stub id — GetInEdges keyed
// by the `unresolved::<Name>` target, so no new index is needed: the
// stub id IS the in-edge bucket key — and runs the normal per-edge
// resolution against them. Both the bare and the `<repoPrefix>::`
// multi-repo stub forms are probed.
func (r *Resolver) resolveIncomingLocked(filePath string, stats *ResolveStats) {
	defNodes := r.graph.GetFileNodes(filePath)
	if len(defNodes) == 0 {
		return
	}
	seen := make(map[string]struct{}, len(defNodes))
	var stubKeys []string
	for _, n := range defNodes {
		if n == nil || n.Name == "" || !basetypes.IsReferenceableSymbol(n.Kind) {
			continue
		}
		if _, dup := seen[n.Name]; dup {
			continue
		}
		seen[n.Name] = struct{}{}
		stubKeys = append(stubKeys, basetypes.UnifiedUnresolvedMarker+n.Name)
		if n.RepoPrefix != "" {
			stubKeys = append(stubKeys, n.RepoPrefix+"::"+basetypes.UnifiedUnresolvedMarker+n.Name)
		}
	}
	if len(stubKeys) == 0 {
		return
	}

	var reindexBatch []graph_store.EdgeReindex
	var jobs []reindexJob
	for _, key := range stubKeys {
		for _, e := range r.graph.GetInEdges(key) {
			if e == nil || !repoutils.IsUnresolvedTarget(e.To) {
				continue
			}
			oldTo, changed := r.resolveEdge(e, stats)
			if changed {
				reindexBatch = append(reindexBatch, graph_store.EdgeReindex{Edge: e, OldTo: oldTo})
				jobs = append(jobs, reindexJob{
					edge:       e,
					oldTo:      oldTo,
					newTo:      e.To,
					kind:       e.Kind,
					confidence: e.Confidence,
					origin:     e.Origin,
				})
			}
		}
	}
	if len(reindexBatch) > 0 {
		r.graph.ReindexEdges(reindexBatch)
	}

	// Same cross-package name-match guard ResolveFile applies: revert a
	// weak-tier call edge whose freshly-bound target lives in a package
	// the caller never imports.
	if len(jobs) > 0 {
		if closure := r.buildImportClosure(); len(closure) > 0 {
			if guarded := r.guardCrossPackageCallEdges(jobs, closure); guarded > 0 {
				if stats.Resolved >= guarded {
					stats.Resolved -= guarded
				} else {
					stats.Resolved = 0
				}
				stats.Unresolved += guarded
			}
		}
	}
}

// resolveEdge mutates e.To in place and returns the prior value
// when a resolution actually happened (i.e. e.To != oldTo). The
// caller decides whether to call graph.ReindexEdge immediately
// (single-threaded ResolveFile) or to defer the reindex (parallel
// ResolveAll). When nothing changed the returned bool is false.
func (r *Resolver) resolveEdge(e *basetypes.Edge, stats *ResolveStats) (oldTo string, changed bool) {
	oldTo = e.To
	// basetypes.UnresolvedName handles both `unresolved::Name` (legacy)
	// and `<repoPrefix>::unresolved::Name` (multi-repo COPY rewrite).
	// strings.TrimPrefix only stripped the bare form, leaving every
	// multi-repo edge with target=full-id and no downstream pattern
	// match — that was the root cause of find_usages returning zero
	// callers across the whole gortex repo.
	target := repoutils.UnresolvedName(e.To)
	if target == "" {
		// Not an unresolved stub at all — fall through with the raw
		// id so the pattern dispatch below sees the original value.
		target = strings.TrimPrefix(e.To, unresolvedPrefix)
	}

	// Resolve-time LSP hot-path. Consulted for TS/JS/JSX/TSX files
	// (and any other languages a future helper claims via
	// SupportsPath). When the LSP wins, the edge is stamped with
	// OriginLSPResolved and resolved_by=lsp; the heuristic path is
	// skipped. When it loses (no helper, no answer, no match), we
	// fall through to the existing heuristic cascade unchanged so
	// the edge still gets the best best-effort target.
	if r.tryResolveViaLSP(e, target, stats) {
		return oldTo, e.To != oldTo
	}

	// 扩展插件优先尝试：如果注册的 EdgeResolver 认为自己能处理该边，
	// 则先交给插件解析。插件只在返回非空目标且无错误时接管。
	if r.registry != nil {
		statsCopy := *stats
		ctx := &core.ResolveContext{Stats: &statsCopy}
		for _, plugin := range r.registry.EdgeResolvers() {
			if plugin == nil || !plugin.Match(e, target) {
				continue
			}
			resolvedTo, confidence, err := plugin.Resolve(ctx, e, target)
			if err != nil || resolvedTo == "" {
				continue
			}
			e.To = resolvedTo
			e.Confidence = confidence
			stats.Resolved++
			return oldTo, true
		}
	}

	switch {
	case strings.HasPrefix(target, "grpc::"):
		// gRPC client-stub call placeholder
		// (`unresolved::grpc::<Service>::<Method>`). Landed on the
		// server-side handler by the graph-wide ResolveGRPCStubCalls
		// pass, which needs the whole graph plus InferImplements — the
		// per-edge resolver can't see that. Leave the edge untouched.
		return oldTo, false
	case strings.HasPrefix(target, "pyrel::"):
		// Python relative-import placeholder
		// (`unresolved::pyrel::<projectRootedStem>`). The graph-wide
		// resolveRelativeImports pass lands these on the matching
		// KindFile node once the whole index is built; the per-edge
		// resolver can't see project-layout context. Leave untouched
		// so the post-pass owns rewriting.
		return oldTo, false
	case strings.HasPrefix(target, "import::"):
		r.resolveImport(e, strings.TrimPrefix(target, "import::"), stats)
	case strings.HasPrefix(target, "extern::"):
		// Package-qualified call (json.NewEncoder): the parser attached
		// the full import path + symbol so we don't have to guess a
		// receiver type. resolveExtern accepts type candidates too, so a
		// package-qualified embedded type (`extern::pkg::Base`) keeps
		// its precise import-path evidence here rather than falling to
		// the same-repo-only resolveTypeRef below.
		r.resolveExtern(e, strings.TrimPrefix(target, "extern::"), stats)
	case e.Kind == basetypes.EdgeExtends || e.Kind == basetypes.EdgeImplements || e.Kind == basetypes.EdgeComposes ||
		e.Kind == basetypes.EdgeReturns || e.Kind == basetypes.EdgeTypedAs:
		// Type-hierarchy and type-position edges must land on a type
		// or interface — never a function or method. Without this
		// gate the default case routes them through resolveFunctionCall
		// which happily matches any same-named function (e.g.
		// `*tsitter.Language` as a return type landed on a method
		// named `Language` instead of the `Language` type alias,
		// hiding every cross-package type reference from the graph
		// and making aliased types look completely unused). The four
		// kinds covered here:
		//   - EdgeExtends/EdgeImplements/EdgeComposes: type hierarchy
		//   - EdgeReturns: function/method return types
		//   - EdgeTypedAs: parameter / variable / field declared types
		// resolveTypeRef accepts only KindType / KindInterface
		// candidates and is placed ahead of the `*.` cases so a
		// selector-shaped supertype target can't slip into method
		// resolution. extern:: targets are handled above — their
		// import path is real cross-repo evidence.
		r.resolveTypeRef(e, target, stats)
	case strings.HasPrefix(target, "*.") && (e.Kind == basetypes.EdgeWrites || e.Kind == basetypes.EdgeReads):
		// Field write/read: prefer a KindField candidate whose
		// receiver matches the edge's receiver_type hint. Falls back
		// to the method-resolution path when no field candidate
		// lands — gives degraded-but-useful behaviour for graphs
		// where the field-node pass hasn't caught up yet.
		//
		// When the fallback resolves to a method, the extractor's
		// EdgeReads label was a placeholder for "selector used as a
		// value" (e.g. `mux.HandleFunc("/p", h.foo)` — h.foo passed,
		// not called). Promote to EdgeReferences so find_usages and
		// get_callers surface the method-value reference. Writes stay
		// as EdgeWrites: assigning a func value to a method-typed
		// field slot is still a write semantically.
		fieldName := strings.TrimPrefix(target, "*.")
		if !r.resolveFieldRef(e, fieldName, stats) {
			before := e.To
			r.resolveMethodCall(e, fieldName, stats)
			if e.Kind == basetypes.EdgeReads && e.To != before {
				e.Kind = basetypes.EdgeReferences
			}
		}
	case strings.HasPrefix(target, "*."):
		// Method call or method-value reference (e.g. h.handleHealth)
		r.resolveMethodCall(e, strings.TrimPrefix(target, "*."), stats)
	case e.Kind == basetypes.EdgeProvides || e.Kind == basetypes.EdgeConsumes:
		// DI-token reference — the target is a named value (injection
		// token), usually an `export const`, that the resolver's
		// function/method passes would miss because they only accept
		// method/function candidates.
		r.resolveTokenRef(e, target, stats)
	default:
		// For instantiates/references edges, try to resolve as a type first;
		// for calls edges, resolve as a function (original behavior).
		if e.Kind == basetypes.EdgeInstantiates || e.Kind == basetypes.EdgeReferences {
			r.resolveTypeOrFunc(e, target, stats)
		} else {
			before := e.To
			r.resolveFunctionCall(e, target, stats)
			// Promote EdgeReads → EdgeReferences when the resolved
			// target is a function or method. The extractor emits
			// EdgeReads for "bare identifier as value" (e.g. a cobra
			// command's `RunE: runClean` or `&Command{RunE: runFoo}`),
			// because at parse time it can't tell a function pointer
			// from a variable read. Now that we know the target is a
			// function, treat it as a reference so get_callers /
			// find_usages surface the wire-up site. Without this,
			// every CLI-wired command and command-table entry looks
			// like dead code.
			if e.Kind == basetypes.EdgeReads && e.To != before {
				if n := r.cachedGetNode(e.To); n != nil && (n.Kind == basetypes.KindFunction || n.Kind == basetypes.KindMethod) {
					e.Kind = basetypes.EdgeReferences
				}
			}
		}
	}

	return oldTo, e.To != oldTo
}
