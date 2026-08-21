package resolver

import "github.com/winezer0/parser/basetypes"

type callsiteKey struct {
	file string
	line int
}

type resolvedCallsiteKey struct {
	from     string
	to       string
	kind     basetypes.EdgeKind
	file     string
	line     int
	argCount string
}

type unresolvedCallsiteKey struct {
	from     string
	file     string
	line     int
	method   string
	receiver string
	argCount string
}

func resolvedCallsiteOf(edge *basetypes.Edge) resolvedCallsiteKey {
	argCount := ""
	if edge != nil && edge.ArgCount != nil {
		argCount = edge.ArgCount.String()
	}
	return resolvedCallsiteKey{
		from: edge.From, to: edge.To, kind: edge.Kind,
		file: canonicalGraphPath(edge.SourceFile), line: edge.Line,
		argCount: argCount,
	}
}

func isResolvedCallEdge(ctx *ResolverContext, edge *basetypes.Edge) bool {
	if edge == nil || edge.Kind != basetypes.EdgeCalls {
		return false
	}
	if ctx == nil || edge.Meta[basetypes.MetaSpeculative] == true {
		return false
	}
	if node := ctx.nodeByID[edge.To]; node != nil {
		return node.Meta[basetypes.MetaSpeculative] != true
	}
	return basetypes.IsResolvedTarget(edge.To)
}

func mergeResolverEdgeEvidence(existing, incoming *basetypes.Edge) {
	if existing == nil || incoming == nil {
		return
	}
	existing.Vias = basetypes.MergeVias(existing.Vias, incoming.Vias)
	if basetypes.OriginRank(incoming.Origin) > basetypes.OriginRank(existing.Origin) {
		existing.Origin = incoming.Origin
	}
	if incoming.Confidence > existing.Confidence {
		existing.Confidence = incoming.Confidence
	}
	if len(incoming.Meta) == 0 {
		return
	}
	if existing.Meta == nil {
		existing.Meta = make(map[string]any, len(incoming.Meta))
	}
	for key, value := range incoming.Meta {
		if _, exists := existing.Meta[key]; !exists {
			existing.Meta[key] = value
		}
	}
}

func deduplicateUnresolvedCallsites(edges []*basetypes.Edge) ([]*basetypes.Edge, []basetypes.EdgeKey) {
	seen := make(map[unresolvedCallsiteKey]*basetypes.Edge)
	duplicates := make([]basetypes.EdgeKey, 0)
	active := make([]*basetypes.Edge, 0, len(edges))
	for _, edge := range edges {
		if edge == nil || edge.Kind != basetypes.EdgeCalls || !isCanonicalUnresolvedTarget(edge.To) {
			active = append(active, edge)
			continue
		}
		target := basetypes.ParseUnifiedNodeID(edge.To)
		method := toNodeSymbolName(target)
		if method == "" {
			method = edge.To
		}
		receiver := ""
		if edge.Meta != nil {
			receiver, _ = edge.Meta[basetypes.MetaReceiverType].(string)
		}
		argCount := ""
		if edge.ArgCount != nil {
			argCount = edge.ArgCount.String()
		}
		key := unresolvedCallsiteKey{
			from: edge.From, file: canonicalGraphPath(edge.SourceFile), line: edge.Line,
			method: method, receiver: simpleTypeName(receiver), argCount: argCount,
		}
		if winner, exists := seen[key]; exists {
			mergeResolverEdgeEvidence(winner, edge)
			duplicates = append(duplicates, basetypes.EdgeKeyOf(edge))
			continue
		}
		seen[key] = edge
		active = append(active, edge)
	}
	return active, duplicates
}

// buildCallsiteIndex groups call edges by their source location for dataflow resolution.
func buildCallsiteIndex(edges []*basetypes.Edge) map[callsiteKey][]*basetypes.Edge {
	index := make(map[callsiteKey][]*basetypes.Edge)
	for _, edge := range edges {
		if edge == nil || edge.Kind != basetypes.EdgeCalls {
			continue
		}
		key := callsiteKey{file: canonicalGraphPath(edge.SourceFile), line: edge.Line}
		index[key] = append(index[key], edge)
	}
	return index
}

// callsiteCalls returns calls emitted at the same location as edge.
func (ctx *ResolverContext) callsiteCalls(edge *basetypes.Edge) []*basetypes.Edge {
	if ctx == nil || edge == nil {
		return nil
	}
	key := callsiteKey{file: canonicalGraphPath(edge.SourceFile), line: edge.Line}
	return ctx.callsBySite[key]
}
