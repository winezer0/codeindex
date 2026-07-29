package synthesis

import (
	"github.com/winezer0/codeindex/pkg/contractmodel"
	"github.com/winezer0/parser/basetypes"
)

const viaContracts = "contracts"

// contractNode converts a Contract to a canonical KindContract node.
func contractNode(c model.Contract) *basetypes.Node {
	nodeID := model.ContractNodeID(c)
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
func contractSymbolEdges(c model.Contract) []*basetypes.Edge {
	if c.SymbolID == "" || c.ID == "" {
		return nil
	}
	kind := basetypes.EdgeConsumes
	if c.Role == model.RoleProvider {
		kind = basetypes.EdgeProvides
	}
	contractNodeID := model.ContractNodeID(c)
	edges := []*basetypes.Edge{newContractEdge(c, contractNodeID, kind, c.Confidence)}
	if routeKind, ok := routeEdgeKind(c); ok {
		edges = append(edges, newContractEdge(c, contractNodeID, routeKind, c.Confidence))
	}
	return edges
}

func routeEdgeKind(c model.Contract) (basetypes.EdgeKind, bool) {
	switch c.Type {
	case model.ContractHTTP, model.ContractGRPC, model.ContractGraphQL, model.ContractWS:
		if c.Role == model.RoleProvider {
			return basetypes.EdgeHandlesRoute, true
		}
	case model.ContractTopic:
		if c.Role == model.RoleProvider {
			return basetypes.EdgeProducesTopic, true
		}
		if c.Role == model.RoleConsumer {
			return basetypes.EdgeConsumesTopic, true
		}
	}
	return "", false
}

func newContractEdge(c model.Contract, to string, kind basetypes.EdgeKind, confidence float64) *basetypes.Edge {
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
			basetypes.MetaContractNodeID: model.ContractNodeID(c),
			basetypes.MetaType:           string(c.Type),
			basetypes.MetaRole:           string(c.Role),
		},
	}
	edge.NormalizeEdge()
	return edge
}
