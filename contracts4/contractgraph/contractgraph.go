// Package contractgraph builds graph nodes and edges for contracts4 facts.
package contractgraph

import (
	"github.com/winezer0/codeindex/contracts4/model"
	"github.com/winezer0/parser/basetypes"
)

const viaContracts4 = "contracts4"

// Node 将 Contract 转换为规范 KindContract 节点。
// 入参 c 为契约事实；返回值为可写入图谱的契约节点。
func Node(c model.Contract) *basetypes.Node {
	meta := map[string]any{
		basetypes.MetaType:         string(c.Type),
		basetypes.MetaRole:         string(c.Role),
		basetypes.MetaSymbolID:     c.SymbolID,
		basetypes.MetaLine:         c.Line,
		basetypes.MetaConfidence:   c.Confidence,
		basetypes.MetaContractID:   c.ID,
		basetypes.MetaContractMeta: c.Meta,
	}
	nodeID := ContractNodeID(c)
	meta[basetypes.MetaContractNodeID] = nodeID
	return &basetypes.Node{
		ID:          nodeID,
		Kind:        basetypes.KindContract,
		Name:        c.ID,
		FilePath:    c.FilePath,
		StartLine:   c.Line,
		Language:    "contract",
		RepoPrefix:  c.RepoPrefix,
		WorkspaceID: c.WorkspaceID,
		ProjectID:   c.ProjectID,
		PkgName:     c.PkgName,
		Meta:        meta,
	}
}

// ContractNodeID 返回 Contract 对应的实际图节点 ID。
// 入参 c 为契约事实；返回值优先使用 NodeID，空值回退到规范契约 ID。
func ContractNodeID(c model.Contract) string {
	if c.NodeID != "" {
		return c.NodeID
	}
	return c.ID
}

// SymbolEdges 为 Contract 构造符号到契约的关系边。
// 入参 c 为契约事实；返回值包含通用 provides/consumes 边和必要的专用边。
func SymbolEdges(c model.Contract) []*basetypes.Edge {
	if c.SymbolID == "" || c.ID == "" {
		return nil
	}
	kind := basetypes.EdgeConsumes
	if c.Role == model.RoleProvider {
		kind = basetypes.EdgeProvides
	}
	edges := []*basetypes.Edge{newContractEdge(c, ContractNodeID(c), kind, c.Confidence)}
	if routeKind, ok := routeEdgeKind(c); ok {
		edges = append(edges, newContractEdge(c, ContractNodeID(c), routeKind, c.Confidence))
	}
	return edges
}

// MatchEdge 构造契约匹配关系边。
// 入参 provider/consumer 为匹配双方；返回值为 consumer contract -> provider contract 的 matches 边。
func MatchEdge(provider, consumer model.Contract, crossRepo bool) *basetypes.Edge {
	from := ContractNodeID(consumer)
	to := ContractNodeID(provider)
	if from == "" || to == "" || from == to {
		return nil
	}
	confidence := provider.Confidence
	if consumer.Confidence > 0 && (confidence == 0 || consumer.Confidence < confidence) {
		confidence = consumer.Confidence
	}
	if confidence == 0 {
		confidence = 0.85
	}
	edge := newContractEdge(provider, to, basetypes.EdgeMatches, confidence)
	edge.From = from
	edge.Meta[basetypes.MetaContractID] = provider.ID
	edge.Meta[basetypes.MetaCrossRepo] = crossRepo
	edge.Meta[basetypes.MetaSource] = "match"
	return edge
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
		Via:        viaContracts4,
		Meta: map[string]any{
			basetypes.MetaContractID:     c.ID,
			basetypes.MetaContractNodeID: ContractNodeID(c),
			basetypes.MetaType:           string(c.Type),
			basetypes.MetaRole:           string(c.Role),
		},
	}
	basetypes.NormalizeEdge(edge)
	return edge
}
