package passes

import (
	"context"
	"path/filepath"
	"strconv"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/resolver/callfilter"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/langmeta/callshape"
	"github.com/winezer0/parser/langmeta/stdlib"
)

// SynthesizeExternalCalls creates placeholder nodes for calls to unindexed external packages.
// Returns the number of edges redirected to synthesized nodes.
func SynthesizeExternalCalls(ctx context.Context, g graph_store.ContextGraphWriter) (int, error) {
	filter, err := callfilter.LoadEmbedded()
	if err != nil {
		return 0, err
	}
	synthesized, _, err := SynthesizeExternalCallsWithFilter(ctx, g, filter)
	return synthesized, err
}

// ExternalCallOptions controls optional low-confidence external call synthesis.
type ExternalCallOptions struct {
	EnableStdlibCallableFallback bool
}

// SynthesizeExternalCallsWithFilter creates external placeholders and removes configured low-value calls.
func SynthesizeExternalCallsWithFilter(ctx context.Context, g graph_store.ContextGraphWriter, filter *callfilter.Filter) (int, callfilter.Stats, error) {
	return SynthesizeExternalCallsWithFilterOptions(ctx, g, filter, ExternalCallOptions{EnableStdlibCallableFallback: true})
}

// SynthesizeExternalCallsWithFilterOptions creates external placeholders using explicit policy options.
func SynthesizeExternalCallsWithFilterOptions(ctx context.Context, g graph_store.ContextGraphWriter, filter *callfilter.Filter, options ExternalCallOptions) (int, callfilter.Stats, error) {
	var stats callfilter.Stats
	if g == nil {
		return 0, stats, nil
	}
	if filter == nil {
		var err error
		filter, err = callfilter.LoadEmbedded()
		if err != nil {
			return 0, stats, err
		}
	}
	synthesized := 0
	var filtered []FilteredCall
	edges, err := graph_store.ReadEdgesByKindStrict(ctx, g, basetypes.EdgeCalls)
	if err != nil {
		return 0, stats, err
	}
	for e := range edges {
		if match, ok := filter.MatchCall(e); ok {
			filtered = append(filtered, FilteredCall{Key: basetypes.EdgeKeyOf(e), Match: match})
			continue
		}
		moduleClass, ok := externalTargetClass(e)
		if !ok {
			continue
		}
		if isStructuredStdlibReceiverCall(e) {
			changed := normalizeExternalEdgeProvenance(e)
			if e.TargetModuleClass != moduleClass {
				e.TargetModuleClass = moduleClass
				e.ResolutionState = basetypes.ResolutionExternal
				changed = true
			}
			retargeted, err := ensureExternalCallNode(ctx, g, e, moduleClass)
			if err != nil {
				return synthesized, stats, err
			}
			if !retargeted && changed {
				if err := g.PersistEdgeAttributesContext(ctx, e); err != nil {
					return synthesized, stats, err
				}
			}
			continue
		}
		canonical, err := canonicalExternalCallTarget(ctx, e, g)
		if err != nil {
			return synthesized, stats, err
		}
		fallback, err := graph_store.ReadNodeStrict(ctx, g, e.From)
		if err != nil {
			return synthesized, stats, err
		}
		if canonical != nil && externalTargetScopeMatches(canonical.ScopeID, fallback) {
			changed := normalizeExternalEdgeProvenance(e)
			if e.TargetModuleClass == basetypes.ModuleUnknown {
				e.TargetModuleClass = moduleClass
				e.ResolutionState = basetypes.ResolutionExternal
				changed = true
			}
			if changed {
				if err := g.PersistEdgeAttributesContext(ctx, e); err != nil {
					return synthesized, stats, err
				}
			}
			continue
		}
		toNode, ok := buildExternalCallToNode(e, moduleClass, options.EnableStdlibCallableFallback)
		if !ok {
			continue
		}
		if moduleClass == basetypes.ModuleStandardLibrary && stdlibCallableUsesFallback(e, toNode, externalCallLanguage(toNode)) {
			if e.Meta == nil {
				e.Meta = make(map[string]any)
			}
			e.Meta[basetypes.MetaCallableFallback] = true
			e.ResolutionEvidence |= basetypes.EvidenceExplicitImport | basetypes.EvidenceHeuristic
			e.Origin = basetypes.OriginASTInferred
		}
		inheritExternalScope(&toNode, fallback)
		normalizeExternalPersistenceTarget(&toNode)
		node, err := materializeExternalCallNode(ctx, g, toNode, moduleClass, fallback)
		if err != nil {
			return synthesized, stats, err
		}
		e.TargetModuleClass = moduleClass
		e.ResolutionState = basetypes.ResolutionExternal
		normalizeExternalEdgeProvenance(e)
		changed, err := graph_store.EnsureResolvedTargetAndRetargetEdge(ctx, g, node, e)
		if err != nil {
			return synthesized, stats, err
		}
		if !changed {
			if err := g.PersistEdgeAttributesContext(ctx, e); err != nil {
				return synthesized, stats, err
			}
			continue
		}
		synthesized++
	}
	cleanupStats, err := RemoveFilteredCalls(ctx, g, filtered)
	if err != nil {
		return synthesized, stats, err
	}
	stats.Merge(cleanupStats)
	return synthesized, stats, nil
}

// externalTargetScopeMatches reports whether a persisted external target is
// already canonical for the caller's graph scope. Scoped graphs must not keep
// a shared unscoped synthetic target, even when that target already exists.
func externalTargetScopeMatches(targetScope string, fallback *basetypes.Node) bool {
	return fallback == nil || fallback.ScopeID == "" || targetScope == fallback.ScopeID
}

// NormalizeExternalCallProvenance upgrades structured standard-library calls
// that were already materialized by another resolver pass.
func NormalizeExternalCallProvenance(ctx context.Context, g graph_store.ContextGraphWriter) (int, error) {
	if g == nil {
		return 0, nil
	}
	updated := 0
	exactCalls := make(map[string][]*basetypes.Edge)
	lineCalls := make(map[string][]*basetypes.Edge)
	edges, err := graph_store.ReadAllEdgesStrict(ctx, g)
	if err != nil {
		return 0, err
	}
	var targetIDs []string
	seen := map[string]bool{}
	for _, edge := range edges {
		if edge == nil || edge.Kind != basetypes.EdgeCalls {
			continue
		}
		exactCalls[externalCallsiteKey(edge)] = append(exactCalls[externalCallsiteKey(edge)], edge)
		lineCalls[externalCallsiteLineKey(edge)] = append(lineCalls[externalCallsiteLineKey(edge)], edge)
		if !edge.HasUnresolvedTarget() && (basetypes.IsExternalEdge(edge) || edge.Origin == basetypes.OriginTextMatched) && !seen[edge.To] {
			targetIDs = append(targetIDs, edge.To)
			seen[edge.To] = true
		}
	}
	targets, err := graph_store.ReadNodesByIDsWithoutValueFlowDiagnosticsStrict(ctx, g, targetIDs)
	if err != nil {
		return 0, err
	}
	for _, edge := range edges {
		if edge == nil {
			continue
		}
		key := externalCallsiteKey(edge)
		changed := false
		if edge.Kind == basetypes.EdgeReturnsTo && edge.Origin == basetypes.OriginTextMatched {
			for _, call := range exactCalls[key] {
				if call != nil && call.To == edge.From && call.Origin != basetypes.OriginTextMatched {
					edge.TargetModuleClass = call.TargetModuleClass
					edge.ResolutionState = call.ResolutionState
					edge.Origin = call.Origin
					changed = true
					break
				}
			}
		}
		if edge.Origin == basetypes.OriginTextMatched && isStructuredStandardLibraryCall(edge, externalCallIdentity(edge, targets)) {
			edge.TargetModuleClass = basetypes.ModuleStandardLibrary
			edge.ResolutionState = basetypes.ResolutionExternal
			edge.Origin = basetypes.OriginASTInferred
			changed = true
		}
		if edge.Kind == basetypes.EdgeArgOf && edge.HasUnresolvedTarget() {
			call := uniqueExternalCallTarget(edge, exactCalls[key], lineCalls[externalCallsiteLineKey(edge)], targets)
			if call != nil {
				target := targets[call.To]
				if target != nil {
					edge.TargetModuleClass = call.TargetModuleClass
					edge.ResolutionState = call.ResolutionState
					edge.Origin = call.Origin
					if edge.Meta != nil && edge.Meta[basetypes.MetaCalleeTarget] == edge.To {
						edge.Meta[basetypes.MetaCalleeTarget] = call.To
					}
					retargeted, retargetErr := graph_store.EnsureResolvedTargetAndRetargetEdge(ctx, g, target, edge)
					if retargetErr != nil {
						return updated, retargetErr
					}
					if !retargeted {
						if persistErr := g.PersistEdgeAttributesContext(ctx, edge); persistErr != nil {
							return updated, persistErr
						}
					}
					updated++
				}
			}
		}
		if changed {
			if err := g.PersistEdgeAttributesContext(ctx, edge); err != nil {
				return updated, err
			}
			updated++
		}
	}
	return updated, nil
}

// uniqueExternalCallTarget selects one authoritative target without guessing between same-line calls.
func uniqueExternalCallTarget(edge *basetypes.Edge, exact, sameLine []*basetypes.Edge, targets map[string]*basetypes.Node) *basetypes.Edge {
	if edge == nil {
		return nil
	}
	if selected := uniqueNamedExternalCall(edge, exact, targets); selected != nil {
		return selected
	}
	return uniqueNamedExternalCall(edge, sameLine, targets)
}

func uniqueNamedExternalCall(edge *basetypes.Edge, calls []*basetypes.Edge, targets map[string]*basetypes.Node) *basetypes.Edge {
	requested := edge.TargetIdentity()
	argument := basetypes.DataflowFactFromEdge(edge)
	var selected *basetypes.Edge
	for _, call := range calls {
		if call == nil || call.ResolutionState != basetypes.ResolutionExternal ||
			(argument.CallerCallable != "" && argument.CallerCallable != call.From) ||
			!sameCallTargetName(requested, externalCallIdentity(call, targets)) {
			continue
		}
		invocation := basetypes.DataflowFactFromEdge(call)
		if argument.OccurrenceID != "" && invocation.OccurrenceID != "" && argument.OccurrenceID != invocation.OccurrenceID {
			continue
		}
		if selected != nil && selected.To != call.To {
			return nil
		}
		selected = call
	}
	return selected
}

func externalCallIdentity(edge *basetypes.Edge, targets map[string]*basetypes.Node) basetypes.ToNode {
	if target := targets[edge.To]; target != nil {
		return target.IdentityTarget()
	}
	return edge.TargetIdentity()
}

func sameCallTargetName(argument, call basetypes.ToNode) bool {
	name := argument.SymbolName()
	return name != "" && name == call.SymbolName()
}

func externalCallsiteKey(edge *basetypes.Edge) string {
	if edge == nil {
		return ""
	}
	return filepath.ToSlash(edge.SourceFile) + ":" + strconv.Itoa(edge.Line) + ":" + strconv.Itoa(edge.SourceCol)
}

func externalCallsiteLineKey(edge *basetypes.Edge) string {
	if edge == nil {
		return ""
	}
	return filepath.ToSlash(edge.SourceFile) + ":" + strconv.Itoa(edge.Line)
}

// isStructuredStandardLibraryCall identifies resolved external call targets
// without a local file definition.
func isStructuredStandardLibraryCall(edge *basetypes.Edge, target basetypes.ToNode) bool {
	if edge == nil || edge.Kind != basetypes.EdgeCalls {
		return false
	}
	if !target.IsResolved || target.PkgName == "" {
		return false
	}
	language := target.Language
	if language == "" {
		language = basetypes.LanguageGo
	}
	return stdlib.IsStdLib(language, target.PkgName) && knownStdlibExternalTarget(edge, target, language, true)
}

// isStructuredStdlibReceiverCall checks whether a stdlib receiver method call already has a structured target.
func isStructuredStdlibReceiverCall(e *basetypes.Edge) bool {
	moduleClass, ok := externalTargetClass(e)
	if !ok || moduleClass != basetypes.ModuleStandardLibrary {
		return false
	}
	toNode := e.TargetIdentity()
	if !toNode.IsResolved || toNode.PkgName == "" || toNode.TypeName == "" {
		return false
	}
	language := toNode.Language
	if language == "" {
		language = basetypes.LanguageGo
	}
	return knownStdlibExternalTarget(e, toNode, language, true)
}

// buildExternalCallToNode constructs a placeholder node for an external call.
func buildExternalCallToNode(e *basetypes.Edge, moduleClass basetypes.ModuleClass, enableStdlibCallableFallback bool) (basetypes.ToNode, bool) {
	oldTo := e.TargetIdentity()
	importPath := oldTo.PkgName
	if importPath == "" || !basetypes.IsExternalModuleClass(moduleClass) {
		return basetypes.ToNode{}, false
	}
	language := externalCallLanguage(oldTo)
	if language == "" {
		language = basetypes.LanguageGo
	}
	if moduleClass == basetypes.ModuleStandardLibrary && !knownStdlibExternalTarget(e, oldTo, language, enableStdlibCallableFallback) {
		return basetypes.ToNode{}, false
	}
	toNode := basetypes.ToNode{
		NodeKind:   chooseExternalCallKind(oldTo),
		Name:       externalCallName(oldTo, importPath),
		QualName:   oldTo.QualName,
		PkgName:    importPath,
		Language:   externalCallLanguage(oldTo),
		Ecosys:     oldTo.Ecosys,
		ArgCount:   oldTo.ArgCount,
		Version:    oldTo.Version,
		ImportType: externalCallImportType(oldTo),
		TypeName:   oldTo.TypeName,
		ScopeID:    oldTo.ScopeID,
		IsResolved: true,
	}
	return toNode, true
}
func knownStdlibExternalTarget(edge *basetypes.Edge, target basetypes.ToNode, language string, enableStdlibCallableFallback bool) bool {
	if target.NodeKind != basetypes.KindFunction && target.NodeKind != basetypes.KindMethod {
		return true
	}
	if target.NodeKind == basetypes.KindMethod && target.TypeName == "" {
		return false
	}
	if externalCallName(target, target.PkgName) == "" {
		return false
	}
	if target.NodeKind == basetypes.KindMethod {
		method, ok := stdlib.LookupReceiverMethod(language, target.PkgName, target.TypeName, externalCallName(target, target.PkgName))
		if ok {
			_, ok = stdlib.MatchMethod(method, callshape.FromEdge(edge))
			return ok
		}
		return enableStdlibCallableFallback && stdlib.AllowsCallableFallback(language, target.PkgName, basetypes.KindMethod)
	}
	function, ok := stdlib.LookupFunction(language, target.PkgName, externalCallName(target, target.PkgName))
	if ok {
		_, ok = stdlib.MatchFunction(function, callshape.FromEdge(edge))
		return ok
	}
	return enableStdlibCallableFallback && stdlib.AllowsCallableFallback(language, target.PkgName, basetypes.KindFunction)
}

func stdlibCallableUsesFallback(edge *basetypes.Edge, target basetypes.ToNode, language string) bool {
	name := externalCallName(target, target.PkgName)
	switch target.NodeKind {
	case basetypes.KindFunction:
		_, exact := stdlib.LookupFunction(language, target.PkgName, name)
		return !exact && stdlib.AllowsCallableFallback(language, target.PkgName, basetypes.KindFunction)
	case basetypes.KindMethod:
		_, exact := stdlib.LookupReceiverMethod(language, target.PkgName, target.TypeName, name)
		return !exact && target.TypeName != "" && stdlib.AllowsCallableFallback(language, target.PkgName, basetypes.KindMethod)
	default:
		return false
	}
}
func edgeCallArgCount(edge *basetypes.Edge, target basetypes.ToNode) *basetypes.ArityRange {
	if edge != nil && edge.ArgCount != nil {
		return edge.ArgCount
	}
	return target.ArgCount
}
