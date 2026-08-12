package synthesis

import (
	"strings"

	"github.com/winezer0/codeindex/separser/contractmodel"
	"github.com/winezer0/parser/basetypes"
)

const viaContracts = "contracts"

// contractNode converts a Contract to a canonical KindContract node.
func contractNode(c contractmodel.Contract) *basetypes.Node {
	nodeID := contractmodel.ContractNodeID(c)
	meta := map[string]any{
		basetypes.MetaType:           string(c.Type),
		basetypes.MetaRole:           string(c.Role),
		basetypes.MetaSymbolID:       c.SymbolID,
		basetypes.MetaLine:           c.Line,
		basetypes.MetaConfidence:     c.Confidence,
		basetypes.MetaContractID:     c.ID,
		basetypes.MetaContractMeta:   c.Meta,
		basetypes.MetaContractNodeID: nodeID,
	}
	return &basetypes.Node{
		ID:          nodeID,
		Kind:        basetypes.KindContract,
		Name:        c.ID,
		FilePath:    c.FilePath,
		StartLine:   c.Line,
		Language:    basetypes.LanguageContract,
		RepoPrefix:  c.RepoPrefix,
		WorkspaceID: c.WorkspaceID,
		ProjectID:   c.ProjectID,
		PkgName:     c.PkgName,
		Meta:        meta,
	}
}

// contractSymbolEdges constructs symbol-to-contract relationship edges for a Contract.
func contractSymbolEdges(c contractmodel.Contract) []*basetypes.Edge {
	if c.ID == "" {
		return nil
	}
	if c.SymbolID == "" {
		return unresolvedRouteEdges(c)
	}
	kind := basetypes.EdgeConsumes
	if c.Role == contractmodel.RoleProvider {
		kind = basetypes.EdgeProvides
	}
	contractNodeID := contractmodel.ContractNodeID(c)
	edges := []*basetypes.Edge{newContractEdge(c, contractNodeID, kind, c.Confidence)}
	if routeKind, ok := routeEdgeKind(c); ok {
		edges = append(edges, newContractEdge(c, contractNodeID, routeKind, c.Confidence))
	}
	return edges
}

// unresolvedRouteEdges creates route-to-UNRS edges for unresolved provider handlers.
func unresolvedRouteEdges(c contractmodel.Contract) []*basetypes.Edge {
	if c.Role != contractmodel.RoleProvider || !isDispatchableRouteType(c.Type) {
		return nil
	}
	candidates, _ := c.Meta[basetypes.MetaRouteHandlers].([]string)
	contractNodeID := contractmodel.ContractNodeID(c)
	edges := make([]*basetypes.Edge, 0, len(candidates))
	for _, candidate := range candidates {
		toNode, ok := unresolvedRouteHandler(candidate, c)
		if !ok {
			continue
		}
		edge := &basetypes.Edge{
			From:       contractNodeID,
			To:         toNode.ToNodeID(),
			Kind:       basetypes.EdgeRouteDispatches,
			SourceFile: c.FilePath,
			Line:       c.Line,
			Confidence: c.Confidence,
			Origin:     basetypes.OriginTierByEdge(basetypes.EdgeRouteDispatches, c.Confidence, ""),
			Via:        viaContracts,
			Meta: map[string]any{
				basetypes.MetaContractID:     c.ID,
				basetypes.MetaContractNodeID: contractNodeID,
				basetypes.MetaType:           string(c.Type),
				basetypes.MetaRole:           string(c.Role),
			},
		}
		edge.NormalizeEdge()
		edges = append(edges, edge)
	}
	return edges
}

// unresolvedRouteHandler creates a canonical unresolved function target.
func unresolvedRouteHandler(candidate string, c contractmodel.Contract) (basetypes.ToNode, bool) {
	candidate = strings.TrimSpace(candidate)
	if candidate == "" {
		return basetypes.ToNode{}, false
	}
	name := candidate
	pkgName := ""
	if index := strings.LastIndexByte(candidate, '.'); index >= 0 {
		pkgName = candidate[:index]
		name = candidate[index+1:]
	}
	language, _ := c.Meta[basetypes.MetaLanguage].(string)
	return basetypes.ToNode{
		Name:        name,
		QualName:    candidate,
		Language:    language,
		FilePath:    c.FilePath,
		PkgName:     pkgName,
		RepoPrefix:  c.RepoPrefix,
		WorkspaceID: c.WorkspaceID,
		ProjectID:   c.ProjectID,
		NodeKind:    basetypes.KindFunction,
		IsResolved:  false,
	}, true
}

// isDispatchableRouteType reports whether a contract can dispatch to a handler.
func isDispatchableRouteType(contractType contractmodel.ContractType) bool {
	switch contractType {
	case contractmodel.ContractHTTP, contractmodel.ContractGRPC, contractmodel.ContractGraphQL, contractmodel.ContractWS, contractmodel.ContractThrift:
		return true
	default:
		return false
	}
}

func routeEdgeKind(c contractmodel.Contract) (basetypes.EdgeKind, bool) {
	switch c.Type {
	case contractmodel.ContractTopic:
		if c.Role == contractmodel.RoleProvider {
			return basetypes.EdgeProducesTopic, true
		}
		if c.Role == contractmodel.RoleConsumer {
			return basetypes.EdgeConsumesTopic, true
		}
	}
	return "", false
}

func newContractEdge(c contractmodel.Contract, to string, kind basetypes.EdgeKind, confidence float64) *basetypes.Edge {
	edge := &basetypes.Edge{
		From:       c.SymbolID,
		To:         to,
		Kind:       kind,
		SourceFile: c.FilePath,
		Line:       c.Line,
		Confidence: confidence,
		Origin:     basetypes.OriginTierByEdge(kind, confidence, ""),
		Via:        viaContracts,
		Meta: map[string]any{
			basetypes.MetaContractID:     c.ID,
			basetypes.MetaContractNodeID: contractmodel.ContractNodeID(c),
			basetypes.MetaType:           string(c.Type),
			basetypes.MetaRole:           string(c.Role),
		},
	}
	edge.NormalizeEdge()
	return edge
}
