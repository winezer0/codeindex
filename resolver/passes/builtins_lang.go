package passes

import (
	"context"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/resolver/callfilter"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/langmeta/builtin"
	"github.com/winezer0/parser/langmeta/system"
)

// ResolveLanguageBuiltins resolves language-specific builtin identifiers to canonical nodes.
// Returns the number of edges resolved.
func ResolveLanguageBuiltins(ctx context.Context, g graph_store.ContextGraphWriter) (int, error) {
	filter, err := callfilter.LoadEmbedded()
	if err != nil {
		return 0, err
	}
	count, _, err := ResolveLanguageBuiltinsWithFilter(ctx, g, filter)
	return count, err
}

// ResolveLanguageBuiltinsWithFilter resolves builtins and removes configured low-value calls.
func ResolveLanguageBuiltinsWithFilter(ctx context.Context, g graph_store.ContextGraphWriter, filter *callfilter.Filter) (int, callfilter.Stats, error) {
	var stats callfilter.Stats
	if filter == nil {
		var err error
		filter, err = callfilter.LoadEmbedded()
		if err != nil {
			return 0, stats, err
		}
	}
	count := 0
	var filtered []FilteredCall
	edges, err := graph_store.ReadEdgesByKindStrict(ctx, g, basetypes.EdgeCalls)
	if err != nil {
		return 0, stats, err
	}
	for e := range edges {
		if e == nil {
			continue
		}
		tn, ok, err := languageBuiltinTarget(ctx, g, e)
		if err != nil {
			return count, stats, err
		}
		if !ok {
			continue
		}
		symbol := tn.Name
		if tn.Method != "" {
			symbol = tn.Method
		}
		if tn.TypeName != "" && symbol != "" {
			if match, matched := filter.MatchCall(e, callfilter.CallHint{Language: tn.Language, Layer: tn.SystemLayer, Package: tn.PkgName, Symbol: tn.TypeName + "." + symbol}); matched {
				filtered = append(filtered, FilteredCall{Key: basetypes.EdgeKeyOf(e), Match: match})
				continue
			}
		}
		if match, matched := filter.MatchCall(e, callfilter.CallHint{Language: tn.Language, Layer: tn.SystemLayer, Package: tn.PkgName, Symbol: symbol}); matched {
			filtered = append(filtered, FilteredCall{Key: basetypes.EdgeKeyOf(e), Match: match})
			continue
		}
		tn.Method = ""
		node, err := materializeLanguageBuiltinNode(ctx, g, e.From, tn)
		if err != nil {
			return count, stats, err
		}
		canonID := node.ID
		if e.To == canonID {
			continue
		}
		if basetypes.OriginScore(e.Origin) < basetypes.OriginScore(basetypes.OriginASTResolved) {
			e.Origin = basetypes.OriginASTResolved
		}
		e.ResolutionEvidence |= basetypes.EvidenceSystemCatalog
		basetypes.ClearCandidateEvidence(e)
		delete(e.Meta, basetypes.MetaSynthetic)
		delete(e.Meta, basetypes.MetaResolverReason)
		changed, err := graph_store.EnsureResolvedTargetAndRetargetEdge(ctx, g, node, e)
		if err != nil {
			return count, stats, err
		}
		if !changed {
			continue
		}
		count++
	}
	cleanupStats, err := RemoveFilteredCalls(ctx, g, filtered)
	if err != nil {
		return count, stats, err
	}
	stats.Merge(cleanupStats)
	return count, stats, nil
}
func languageBuiltinTarget(ctx context.Context, g graph_store.ContextReader, e *basetypes.Edge) (basetypes.ToNode, bool, error) {
	targetNode := basetypes.ToNodeFromID(e.To)
	if targetNode.IsResolved {
		return basetypes.ToNode{}, false, nil
	}
	lang := targetNode.Language
	if lang == "" {
		var err error
		lang, err = callerLanguage(ctx, g, e.From)
		if err != nil {
			return basetypes.ToNode{}, false, err
		}
	}
	if lang == "" {
		return basetypes.ToNode{}, false, nil
	}
	targetNode.Language = lang
	decision := system.ResolveBuiltinCall(targetNode, e, basetypes.HasCandidateEvidence(e))
	if !decision.Resolved() {
		return basetypes.ToNode{}, false, nil
	}
	targetNode.NodeKind = decision.Result.Kind
	if decision.Result.Kind == basetypes.KindFunction {
		targetNode.Name, targetNode.Method, targetNode.TypeName = decision.Result.Name, "", ""
	}
	tn, ok := lookupLanguageBuiltinToNode(lang, targetNode)
	return tn, ok, nil
}
func lookupLanguageBuiltinToNode(lang string, target basetypes.ToNode) (basetypes.ToNode, bool) {
	for _, name := range builtinNameCandidates(target) {
		kind, ok := lookupBuiltinKindForTarget(lang, name, target)
		if !ok {
			continue
		}
		declaredArity, _ := builtin.LookupArity(lang, name, kind)
		return basetypes.ToNode{
			NodeKind:    languageBuiltinNodeKind(kind, target),
			Name:        name,
			TypeName:    simpleBuiltinType(target.TypeName),
			Method:      target.Method,
			PkgName:     target.PkgName,
			SystemLayer: basetypes.SystemLayerBuiltin,
			Language:    lang,
			ArgCount:    declaredArity,
			IsResolved:  true,
		}, true
	}
	return basetypes.ToNode{}, false
}

func lookupBuiltinKindForTarget(lang, name string, target basetypes.ToNode) (basetypes.NodeKind, bool) {
	if basetypes.ValidNodeKind(target.NodeKind) {
		return target.NodeKind, builtin.LookupKind(lang, name, target.NodeKind)
	}
	return builtin.LookupUnique(lang, name)
}
func languageBuiltinNodeKind(kind basetypes.NodeKind, target basetypes.ToNode) basetypes.NodeKind {
	if target.Method != "" || kind == basetypes.KindMethod {
		return basetypes.KindMethod
	}
	switch kind {
	case basetypes.KindType:
		return basetypes.KindType
	case basetypes.KindConstant:
		return basetypes.KindConstant
	default:
		return basetypes.KindFunction
	}
}
func builtinNameCandidates(target basetypes.ToNode) []string {
	name := target.Name
	method := target.Method
	typeName := simpleBuiltinType(target.TypeName)
	out := make([]string, 0, 4)
	if name != "" {
		out = append(out, name)
	}
	if typeName != "" && method != "" {
		out = append(out, typeName+"."+method)
	}
	if method != "" {
		out = append(out, method, "*."+method)
	}
	return out
}
func simpleBuiltinType(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return ""
	}
	if idx := strings.LastIndexAny(name, ".:"); idx >= 0 {
		name = name[idx+1:]
	}
	return strings.TrimSpace(name)
}
func materializeLanguageBuiltinNode(ctx context.Context, g graph_store.ContextGraphWriter, fallbackID string, tn basetypes.ToNode) (*basetypes.Node, error) {
	fallback, err := graph_store.ReadNodeStrict(ctx, g, fallbackID)
	if err != nil {
		return nil, err
	}
	node, err := graph_store.MaterializeResolvedNode(tn)
	if err != nil {
		return nil, err
	}
	registry, _ := g.(graph_store.ScopeRegistry)
	if err := graph_store.PopulateNodeScopeContext(ctx, registry, node, fallback); err != nil {
		return nil, err
	}
	node.InitNodeID()
	system.AnnotateNodeAvailability(node)
	return node, nil
}
func callerLanguage(ctx context.Context, g graph_store.ContextReader, nodeID string) (string, error) {
	n, err := graph_store.ReadNodeStrict(ctx, g, nodeID)
	if err != nil {
		return "", err
	}
	if n == nil {
		return "", nil
	}
	if n.Language != "" {
		return n.Language, nil
	}
	// Fallback: try meta.
	if n.Meta != nil {
		if lang, ok := n.Meta[basetypes.MetaLanguage].(string); ok {
			return lang, nil
		}
	}
	return "", nil
}
