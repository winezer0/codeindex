package passes

import (
	"context"
	"fmt"
	"path/filepath"
	"strconv"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/resolver/callfilter"
	"github.com/winezer0/parser/basetypes"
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

// SynthesizeExternalCallsWithFilter creates external placeholders and removes configured low-value calls.
func SynthesizeExternalCallsWithFilter(ctx context.Context, g graph_store.ContextGraphWriter, filter *callfilter.Filter) (int, callfilter.Stats, error) {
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
	var reindexBatch []graph_store.EdgeReindex
	edges, err := graph_store.ReadEdgesByKindStrict(ctx, g, basetypes.EdgeCalls)
	if err != nil {
		return 0, stats, err
	}
	for e := range edges {
		if match, ok := filter.MatchCall(e); ok {
			filtered = append(filtered, FilteredCall{Key: basetypes.EdgeKeyOf(e), Match: match})
			continue
		}
		source, ok := externalTargetSource(e)
		if !ok {
			continue
		}
		if isStructuredStdlibReceiverCall(e) {
			reindex, retargeted, err := ensureExternalCallNode(ctx, g, e, source)
			if err != nil {
				return synthesized, stats, err
			}
			changed := normalizeExternalEdgeProvenance(e)
			if e.Source != source {
				e.Source = source
				changed = true
			}
			if retargeted {
				reindexBatch = append(reindexBatch, reindex)
			} else if changed {
				if err := g.PersistEdgeAttributesContext(ctx, e); err != nil {
					return synthesized, stats, err
				}
			}
			continue
		}
		canonical, err := isCanonicalExternalCallTarget(ctx, e.To, g)
		if err != nil {
			return synthesized, stats, err
		}
		fallback, err := graph_store.ReadNodeStrict(ctx, g, e.From)
		if err != nil {
			return synthesized, stats, err
		}
		if canonical && externalTargetScopeMatches(e.To, fallback) {
			changed := normalizeExternalEdgeProvenance(e)
			if e.Source == "" || basetypes.IsTransientSource(e.Source) {
				e.Source = source
				changed = true
			}
			if changed {
				if err := g.PersistEdgeAttributesContext(ctx, e); err != nil {
					return synthesized, stats, err
				}
			}
			continue
		}
		toNode, ok := buildExternalCallToNode(e, source)
		if !ok {
			continue
		}
		inheritExternalScope(&toNode, fallback)
		normalizeExternalPersistenceTarget(&toNode)
		nodeID := toNode.ToNodeID()
		if err := addExternalCallNode(ctx, g, toNode, source, fallback); err != nil {
			return synthesized, stats, err
		}
		reindex, changed := graph_store.RetargetEdge(e, nodeID)
		e.Source = source
		normalizeExternalEdgeProvenance(e)
		if !changed {
			if err := g.PersistEdgeAttributesContext(ctx, e); err != nil {
				return synthesized, stats, err
			}
			continue
		}
		reindexBatch = append(reindexBatch, reindex)
		synthesized++
	}
	cleanupStats, err := RemoveFilteredCalls(ctx, g, filtered)
	if err != nil {
		return synthesized, stats, err
	}
	stats.Merge(cleanupStats)
	if len(reindexBatch) > 0 {
		if err := g.ReindexEdgesContext(ctx, reindexBatch); err != nil {
			return 0, stats, err
		}
	}
	return synthesized, stats, nil
}

// externalTargetScopeMatches reports whether a persisted external target is
// already canonical for the caller's graph scope. Scoped graphs must not keep
// a shared unscoped synthetic target, even when that target already exists.
func externalTargetScopeMatches(target string, fallback *basetypes.Node) bool {
	if fallback == nil || fallback.ScopeID == "" {
		return true
	}
	return basetypes.ParseToNode(target).ScopeID == fallback.ScopeID
}

// NormalizeExternalCallProvenance upgrades structured standard-library calls
// that were already materialized by another resolver pass.
func NormalizeExternalCallProvenance(ctx context.Context, g graph_store.ContextGraphWriter) (int, error) {
	if g == nil {
		return 0, nil
	}
	updated := 0
	calls := make(map[string][]*basetypes.Edge)
	edges, err := graph_store.ReadAllEdgesStrict(ctx, g)
	if err != nil {
		return 0, err
	}
	for _, edge := range edges {
		if edge != nil && edge.Kind == basetypes.EdgeCalls {
			key := filepath.ToSlash(edge.SourceFile) + ":" + strconv.Itoa(edge.Line)
			calls[key] = append(calls[key], edge)
		}
	}
	for _, edge := range edges {
		if edge == nil {
			continue
		}
		changed := false
		if edge.Kind == basetypes.EdgeReturnsTo && edge.Origin == basetypes.OriginTextMatched {
			key := filepath.ToSlash(edge.SourceFile) + ":" + strconv.Itoa(edge.Line)
			for _, call := range calls[key] {
				if call != nil && call.To == edge.From && call.Origin != basetypes.OriginTextMatched {
					edge.Source = call.Source
					edge.Origin = call.Origin
					changed = true
					break
				}
			}
		}
		if isStructuredStandardLibraryCall(edge) && edge.Origin == basetypes.OriginTextMatched {
			edge.Source = basetypes.SourceStd
			edge.Origin = basetypes.OriginASTInferred
			changed = true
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

// isStructuredStandardLibraryCall identifies resolved external call targets
// without a local file definition.
func isStructuredStandardLibraryCall(edge *basetypes.Edge) bool {
	if edge == nil || edge.Kind != basetypes.EdgeCalls {
		return false
	}
	target := basetypes.ParseUnifiedNodeID(edge.To)
	if !target.IsResolved || target.PkgName == "" {
		return false
	}
	language := target.Language
	if language == "" {
		language = basetypes.LanguageGo
	}
	return stdlib.IsStdLib(language, target.PkgName) && knownStdlibExternalTarget(edge, target, language)
}

// isStructuredStdlibReceiverCall checks whether a stdlib receiver method call already has a structured target.
func isStructuredStdlibReceiverCall(e *basetypes.Edge) bool {
	source, ok := externalTargetSource(e)
	if !ok || source != basetypes.SourceStd {
		return false
	}
	toNode := basetypes.ParseToNode(e.To)
	if !toNode.IsResolved || toNode.PkgName == "" || toNode.TypeName == "" {
		return false
	}
	language := toNode.Language
	if language == "" {
		language = basetypes.LanguageGo
	}
	return knownStdlibExternalTarget(e, toNode, language)
}

// buildExternalCallToNode constructs a placeholder node for an external call.
func buildExternalCallToNode(e *basetypes.Edge, source string) (basetypes.ToNode, bool) {
	_, importPath := parseExternalTarget(e.To, source)
	if importPath == "" {
		return basetypes.ToNode{}, false
	}

	oldTo := basetypes.ParseToNode(e.To)
	language := externalCallLanguage(oldTo)
	if language == "" {
		language = basetypes.LanguageGo
	}
	if source == basetypes.SourceStd && !knownStdlibExternalTarget(e, oldTo, language) {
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

func knownStdlibExternalTarget(edge *basetypes.Edge, target basetypes.ToNode, language string) bool {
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
		return ok && stdlib.ArityCompatible(method.ArgCount, edgeCallArgCount(edge, target))
	}
	function, ok := stdlib.LookupFunction(language, target.PkgName, externalCallName(target, target.PkgName))
	return ok && stdlib.ArityCompatible(function.ArgCount, edgeCallArgCount(edge, target))
}

func edgeCallArgCount(edge *basetypes.Edge, target basetypes.ToNode) *basetypes.ArityRange {
	if edge != nil && edge.ArgCount != nil {
		return edge.ArgCount
	}
	return target.ArgCount
}

// ensureExternalCallNode ensures the structured external-call target node is present in graph storage.
// It returns the reindex description when the edge target is normalized.
func ensureExternalCallNode(ctx context.Context, g graph_store.ContextGraphWriter, e *basetypes.Edge, source string) (graph_store.EdgeReindex, bool, error) {
	toNode := basetypes.ParseToNode(e.To)
	if !isResolvedImportTarget(toNode) {
		return graph_store.EdgeReindex{}, false, nil
	}
	fallback, err := graph_store.ReadNodeStrict(ctx, g, e.From)
	if err != nil {
		return graph_store.EdgeReindex{}, false, err
	}
	inheritExternalScope(&toNode, fallback)
	normalizeExternalPersistenceTarget(&toNode)
	// ParseToNode preserves the original canonical ID. Clear it after adding
	// inherited identity fields so ToNodeID regenerates the canonical target.
	toNode.ID = ""
	if err := addExternalCallNode(ctx, g, toNode, source, fallback); err != nil {
		return graph_store.EdgeReindex{}, false, err
	}
	reindex, changed := graph_store.RetargetEdge(e, toNode.ToNodeID())
	return reindex, changed, nil
}

// addExternalCallNode writes the external-call placeholder node.
func addExternalCallNode(ctx context.Context, g graph_store.ContextGraphWriter, toNode basetypes.ToNode, source string, fallback *basetypes.Node) error {
	normalizeExternalPersistenceTarget(&toNode)
	nodeID := toNode.ToNodeID()
	node, err := graph_store.ReadNodeStrict(ctx, g, nodeID)
	if err != nil {
		return err
	}
	if node != nil {
		return nil
	}
	node = &basetypes.Node{
		ID:       nodeID,
		Kind:     toNode.NodeKind,
		Name:     toNode.Name,
		QualName: toNode.QualName,
		Source:   basetypes.NormalizeImportSource(source),
		PkgName:  toNode.PkgName,
		Language: toNode.Language,
		Ecosys:   toNode.Ecosys,
		ArgCount: toNode.ArgCount,
		ScopeID:  toNode.ScopeID,
		TypeName: toNode.TypeName,
		Meta: syntheticExternalCallMeta(source, map[string]any{
			basetypes.MetaExternalCall: true,
			basetypes.MetaImportPath:   toNode.PkgName,
		}),
	}
	registry, _ := g.(graph_store.ScopeRegistry)
	if err := graph_store.PopulateNodeScopeContext(ctx, registry, node, fallback); err != nil {
		return fmt.Errorf("populate external node scope node=%q fallback=%q: %w", node.ScopeID, nodeScopeID(fallback), err)
	}
	return g.AddNodeContext(ctx, node)
}

// normalizeExternalPersistenceTarget keeps synthetic external nodes representable by basetypes.Node.
// Node has no separate Method or unresolved-location fields, so those parser-only dimensions must not
// make the persisted node disagree with its canonical ID.
func normalizeExternalPersistenceTarget(toNode *basetypes.ToNode) {
	if toNode == nil {
		return
	}
	if toNode.NodeKind == basetypes.KindMethod && toNode.Name == "" {
		toNode.Name = toNode.Method
	}
	toNode.Method = ""
	toNode.ImportType = ""
	toNode.Alias = ""
	toNode.Version = ""
	toNode.PosIndex = 0
	toNode.FilePath = ""
	toNode.StartLine = 0
	toNode.StartCol = 0
}

func nodeScopeID(node *basetypes.Node) string {
	if node == nil {
		return ""
	}
	return node.ScopeID
}

func inheritExternalScope(toNode *basetypes.ToNode, fallback *basetypes.Node) {
	if toNode == nil || fallback == nil || toNode.ScopeID != "" {
		return
	}
	toNode.ScopeID = fallback.ScopeID
}

// normalizeExternalEdgeProvenance fills in provenance information for synthetic external node edges.
func normalizeExternalEdgeProvenance(e *basetypes.Edge) bool {
	oldOrigin := e.Origin
	if e.Origin == "" || e.Origin == basetypes.OriginTextMatched {
		// The parser supplied a structured external import target; this is weaker
		// than a local symbol match but is not name-only text matching.
		e.Origin = basetypes.OriginASTInferred
	}
	return e.Origin != oldOrigin
}

func syntheticExternalCallMeta(source string, extra map[string]any) map[string]any {
	source = basetypes.NormalizeImportSource(source)
	meta := map[string]any{
		basetypes.MetaSynthetic: true,
		basetypes.MetaSource:    source,
	}
	for k, v := range extra {
		meta[k] = v
	}
	return meta
}

func isCanonicalExternalCallTarget(ctx context.Context, target string, g graph_store.ContextReader) (bool, error) {
	tn := basetypes.ParseToNode(target)
	if !tn.IsResolved || tn.PkgName == "" {
		return false, nil
	}
	if tn.NodeKind != basetypes.KindModule && tn.NodeKind != basetypes.KindFunction && tn.NodeKind != basetypes.KindMethod {
		return false, nil
	}
	node, err := graph_store.ReadNodeStrict(ctx, g, target)
	if err != nil {
		return false, err
	}
	if node == nil || node.Meta == nil {
		return false, nil
	}
	synthetic, ok := node.Meta[basetypes.MetaSynthetic].(bool)
	if !ok || !synthetic {
		return false, nil
	}
	externalCall, ok := node.Meta[basetypes.MetaExternalCall].(bool)
	return ok && externalCall, nil
}

func chooseExternalCallKind(oldTo basetypes.ToNode) basetypes.NodeKind {
	switch oldTo.NodeKind {
	case basetypes.KindFunction, basetypes.KindMethod:
		return oldTo.NodeKind
	default:
		return basetypes.KindModule
	}
}

func externalCallName(oldTo basetypes.ToNode, importPath string) string {
	if oldTo.Method != "" {
		return oldTo.Method
	}
	if oldTo.Name != "" {
		return oldTo.Name
	}
	return importPath
}

func externalCallLanguage(oldTo basetypes.ToNode) string {
	if oldTo.Language != "" {
		return oldTo.Language
	}
	return ""
}

func externalCallImportType(oldTo basetypes.ToNode) string {
	if oldTo.ImportType != "" {
		return oldTo.ImportType
	}
	return basetypes.ImportTypePackage
}

func isExternalTarget(to, source string) bool {
	_, ok := externalTargetSource(&basetypes.Edge{To: to, Source: source})
	return ok
}

// externalTargetSource returns the definitive source of an external call target.
func externalTargetSource(e *basetypes.Edge) (string, bool) {
	if e == nil {
		return "", false
	}
	toNode := basetypes.ParseToNode(e.To)
	language := externalCallLanguage(toNode)
	if language == "" {
		language = basetypes.LanguageGo
	}
	source := basetypes.NormalizeImportSource(e.Source)
	if basetypes.IsExternalSource(source) {
		if source == basetypes.SourceStd && isCallableStdlibTarget(toNode) && !knownStdlibExternalTarget(e, toNode, language) {
			return "", false
		}
		return source, true
	}
	if !isResolvedImportTarget(toNode) {
		if toNode.IsResolved || toNode.PkgName == "" ||
			!isImportTargetSource(source) ||
			!stdlib.IsStdLib(language, toNode.PkgName) ||
			!knownStdlibExternalTarget(e, toNode, language) {
			return "", false
		}
		return basetypes.SourceStd, true
	}
	if basetypes.IsExternalSource(toNode.Ecosys) {
		if toNode.Ecosys == basetypes.SourceStd && isCallableStdlibTarget(toNode) && !knownStdlibExternalTarget(e, toNode, language) {
			return "", false
		}
		return basetypes.NormalizeImportSource(toNode.Ecosys), true
	}
	if stdlib.IsStdLib(language, toNode.PkgName) && (!isCallableStdlibTarget(toNode) || knownStdlibExternalTarget(e, toNode, language)) {
		return basetypes.SourceStd, true
	}
	return "", false
}

func isImportTargetSource(source string) bool {
	return basetypes.NormalizeImportSource(source) == basetypes.SourceImport
}

func isCallableStdlibTarget(target basetypes.ToNode) bool {
	if target.NodeKind != basetypes.KindFunction && target.NodeKind != basetypes.KindMethod {
		return false
	}
	return true
}

// isResolvedImportTarget checks whether the ToNode is a structured import target without a local file.
func isResolvedImportTarget(toNode basetypes.ToNode) bool {
	if !toNode.IsResolved || toNode.PkgName == "" || toNode.FilePath != "" {
		return false
	}
	switch toNode.NodeKind {
	case basetypes.KindModule, basetypes.KindFunction, basetypes.KindMethod:
		return true
	}
	return false
}

func parseExternalTarget(target, source string) (ecosystem, importPath string) {
	toNode := basetypes.ParseToNode(target)
	if toNode.PkgName == "" {
		return "", ""
	}
	if toNode.Ecosys != "" {
		return toNode.Ecosys, toNode.PkgName
	}
	if basetypes.IsExternalSource(source) {
		return source, toNode.PkgName
	}
	return "", ""
}
