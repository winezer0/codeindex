package synthesis
import (
	"github.com/winezer0/codeindex/separser/contractmodel"
	"github.com/winezer0/parser/basetypes"
)
// contractNode converts a Contract to a canonical KindContract node.
func contractNode(c contractmodel.Contract, binding contractSymbolBinding) *basetypes.Node {
	nodeID := contractmodel.ContractNodeID(c)
	meta := map[string]any{
		basetypes.MetaType:                  string(c.Type),
		basetypes.MetaRole:                  string(c.Role),
		basetypes.MetaSymbolID:              c.SymbolID,
		basetypes.MetaLine:                  c.Line,
		basetypes.MetaContractOrigin:        contractOrigin(c),
		basetypes.MetaContractID:            c.ID,
		basetypes.MetaContractMeta:          c.Meta,
		basetypes.MetaContractNodeID:        nodeID,
		basetypes.MetaContractBindingStatus: string(binding.Status),
	}
	if binding.Reason != "" {
		meta[basetypes.MetaContractBindingReason] = binding.Reason
	}
	if len(binding.Candidates) > 0 {
		meta[basetypes.MetaContractBindingCandidates] = binding.Candidates
	}
	return &basetypes.Node{
		ID:          nodeID,
		Kind:        basetypes.KindContract,
		Name:        c.ID,
		// QualName identifies the contract itself. The related handler or
		// consumer symbol is carried separately in MetaSymbolID.
		QualName:    c.ID,
		FilePath:    c.FilePath,
		StartLine:   c.Line,
		TypeName:    string(c.Role),
		Language:    c.Language,
		RepoPrefix:  c.RepoPrefix,
		WorkspaceID: c.WorkspaceID,
		ProjectID:   c.ProjectID,
		PkgName:     c.PkgName,
		Meta:        meta,
	}
}
// contractSymbolEdges constructs symbol-to-contract relationship edges for a Contract.
func contractSymbolEdges(c contractmodel.Contract, sourceID string) []*basetypes.Edge {
	if c.ID == "" {
		return nil
	}
	if c.Role == contractmodel.RoleProvider && isDispatchableRouteType(c.Type) && !routeProvidesAllowed(c) {
		return nil
	}
	if sourceID == "" {
		return nil
	}
	kind := basetypes.EdgeConsumes
	if c.Role == contractmodel.RoleProvider {
		kind = basetypes.EdgeProvides
	}
	contractNodeID := contractmodel.ContractNodeID(c)
	edges := []*basetypes.Edge{newContractEdge(c, sourceID, contractNodeID, kind)}
	if routeKind, ok := routeEdgeKind(c); ok {
		edges = append(edges, newContractEdge(c, sourceID, contractNodeID, routeKind))
	}
	return edges
}
// routeProvidesAllowed prevents unresolved parser facts from becoming authoritative edges.
func routeProvidesAllowed(c contractmodel.Contract) bool {
	if c.Meta == nil {
		return true
	}
	state, _ := c.Meta[basetypes.MetaRouterResolutionState].(string)
	return state != basetypes.RouterResolutionCandidate && state != basetypes.RouterResolutionDynamic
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
func newContractEdge(c contractmodel.Contract, from, to string, kind basetypes.EdgeKind) *basetypes.Edge {
	origin := contractOrigin(c)
	edge := &basetypes.Edge{
		From:       from,
		To:         to,
		Kind:       kind,
		SourceFile: c.FilePath,
		Line:       c.Line,
		Origin:     origin,
		Vias:       []string{basetypes.ViaContracts},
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
func contractOrigin(c contractmodel.Contract) string {
	if c.Origin != "" {
		return c.Origin
	}
	return basetypes.OriginTextMatched
}
