package resolver3

import "github.com/winezer0/parser/basetypes"

func (r *Resolver) resolveSyntheticUnresolved(e *basetypes.Edge, tn basetypes.ToNode, targetName string) bool {
	if !syntheticEligibleEdge(e.Kind) || targetName == "" {
		return false
	}
	language := tn.Language
	if language == "" {
		language = resolverCallerLanguage(r.graph, e.From)
	}
	nodeKind := syntheticNodeKind(e.Kind, tn.NodeKind)
	toNode := basetypes.ToNode{
		NodeKind:   nodeKind,
		Name:       targetName,
		TypeName:   tn.TypeName,
		Method:     tn.Method,
		PkgName:    tn.PkgName,
		Language:   language,
		Ecosys:     "external",
		ArgCount:   tn.ArgCount,
		IsResolved: true,
	}
	nodeID := toNode.ToNodeID()
	if r.graph.GetNode(nodeID) == nil {
		r.graph.AddNode(&basetypes.Node{
			ID:       nodeID,
			Kind:     nodeKind,
			Name:     targetName,
			TypeName: tn.TypeName,
			PkgName:  tn.PkgName,
			Language: language,
			Ecosys:   "external",
			Meta: map[string]any{
				basetypes.MetaSynthetic: true,
				basetypes.MetaExternal:  true,
			},
		})
	}
	e.To = nodeID
	e.Confidence = 0.6
	e.Origin = basetypes.OriginASTResolved
	return true
}

func syntheticEligibleEdge(kind basetypes.EdgeKind) bool {
	switch kind {
	case basetypes.EdgeReads, basetypes.EdgeArgOf, basetypes.EdgeAnnotated, basetypes.EdgeComposes:
		return true
	default:
		return false
	}
}

func syntheticNodeKind(edgeKind basetypes.EdgeKind, targetKind basetypes.NodeKind) basetypes.NodeKind {
	if targetKind != "" {
		return targetKind
	}
	switch edgeKind {
	case basetypes.EdgeReads:
		return basetypes.KindField
	case basetypes.EdgeAnnotated:
		return basetypes.KindType
	case basetypes.EdgeComposes:
		return basetypes.KindType
	default:
		return basetypes.KindFunction
	}
}
