package synthesis

import (
	"strconv"
	"strings"

	"github.com/winezer0/codeindex/separser/contractmodel"
	"github.com/winezer0/parser/basetypes"
)

// contractNode converts a Contract to a canonical KindContract node.
func contractNode(c contractmodel.Contract, binding contractSymbolBinding) *basetypes.Node {
	nodeID := contractmodel.ContractNodeID(c)
	qualName := contractmodel.ContractQualName(c)
	meta := map[string]any{
		basetypes.MetaContractType:          string(c.Type),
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
	for _, key := range []string{basetypes.MetaHTTPHost, basetypes.MetaPath, basetypes.MetaHTTPExternal} {
		if value, ok := c.Meta[key]; ok {
			meta[key] = value
		}
	}
	if len(binding.Candidates) > 0 {
		meta[basetypes.MetaContractBindingCandidates] = binding.Candidates
	}
	return &basetypes.Node{
		ID:   nodeID,
		Kind: basetypes.KindContract,
		Name: c.ID,
		// QualName identifies the readable contract. The logical ContractID,
		// related symbol, and concrete instance ID are persisted separately.
		QualName:    qualName,
		FilePath:    c.FilePath,
		StartLine:   c.Line,
		EndLine:     c.Line,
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
	return []*basetypes.Edge{newContractEdge(c, sourceID, contractNodeID, kind)}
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
	if kind == basetypes.EdgeProvides && isDispatchableRouteType(c.Type) {
		edge.Meta = basetypes.ApplyFrameworkBinding(edge.Meta, basetypes.FrameworkBinding{
			Kind: basetypes.FrameworkBindingRoute, RegistrationID: frameworkRegistrationID(c), RuntimeEntryID: from,
			SourceContractID: contractmodel.ContractNodeID(c), TargetCallableID: from,
			DispatchID: c.ID, Status: basetypes.FrameworkBindingAuthoritative, Evidence: string(basetypes.EdgeProvides),
		})
	}
	edge.NormalizeEdge()
	return edge
}

func frameworkRegistrationID(c contractmodel.Contract) string {
	return strings.Join([]string{c.FilePath, strconv.Itoa(c.Line), c.ID}, ":")
}
func contractOrigin(c contractmodel.Contract) string {
	if c.Origin != "" {
		return c.Origin
	}
	return basetypes.OriginTextMatched
}
