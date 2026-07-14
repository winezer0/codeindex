// Package contracts2 — Layer 2: Synthesis（合成层）
// 从 parser 产出的 KindEvent/KindConfigKey 节点合成 Contract 写入 graph。
// 不再使用 []Contract 中间态——所有 Contract 直接存在于 graph 的 KindContract 节点中。
package contracts2

import (
	"github.com/winezer0/parser/basetypes"
)

// GraphStore 定义 contracts2 需要的图存储接口
type GraphStore interface {
	AddNode(n *basetypes.Node)
	AddEdge(e *basetypes.Edge)
	GetNode(id string) *basetypes.Node
	GetOutEdges(nodeID string) []*basetypes.Edge
	GetAllNodes() []*basetypes.Node
	GetAllEdges() []*basetypes.Edge
}

// graphStore 内部接口别名
type graphStore = GraphStore

// SynthesizeFromParser 从 parser 产出的 KindEvent/KindConfigKey 节点合成 Contract 写入 graph。
// 返回写入的 Contract 节点数量。
func SynthesizeFromParser(g graphStore, filePath string) int {
	nodes := g.GetAllNodes()
	edges := g.GetAllEdges()

	// 索引: eventNode.ID → caller symbolID
	symbolByEvent := make(map[string]string)
	for _, e := range edges {
		if e.Kind == basetypes.EdgeEmits || e.Kind == basetypes.EdgeDefines {
			symbolByEvent[e.To] = e.From
		}
	}

	count := 0
	for _, n := range nodes {
		if n.Kind == basetypes.KindEvent {
			symbolID := symbolByEvent[n.ID]
			if c := contractFromEventNode(n, symbolID, filePath); c != nil {
				commitContractNode(g, c)
				count++
			}
		}
		if n.Kind == basetypes.KindConfigKey {
			symbolID := symbolByEvent[n.ID]
			if c := envContractFromConfigNode(n, symbolID, filePath); c != nil {
				commitContractNode(g, c)
				count++
			}
		}
	}

	// enrich from dataflow edges
	enrichContractNodesFromDataflow(g, edges)

	// consumer contracts from http_client edges
	count += synthesizeConsumerFromDataflow(g, nodes, edges, filePath)

	return count
}

// contractFromEventNode 从 KindEvent 节点构建 Contract 并写入 graph
func contractFromEventNode(n *basetypes.Node, symbolID, filePath string) *Contract {
	eventKind, _ := n.Meta[basetypes.MetaEventKind].(string)
	switch eventKind {
	case "route":
		return httpContractFromEvent(n, symbolID, filePath)
	case "pubsub":
		return topicContractFromEvent(n, symbolID, filePath)
	case "websocket":
		return wsContractFromEvent(n, symbolID, filePath)
	case "di":
		return diContractFromEvent(n, symbolID, filePath)
	}
	return nil
}

// contractFromExtractor 为 regex 提取器保留的入口——从 Extractor 产出写入 graph
func ContractFromExtractor(g graphStore, c Contract) {
	if g.GetNode(c.ID) != nil {
		return // 去重：parser 产出优先
	}
	commitContractNode(g, &c)
}

// commitContractNode 将一个 Contract 写入 graph（KindContract 节点 + EdgeProvides/EdgeConsumes）
func commitContractNode(g graphStore, c *Contract) {
	if c == nil || c.ID == "" {
		return
	}
	// 检查已存在，避免重复
	if g.GetNode(c.ID) != nil {
		return
	}
	node := &basetypes.Node{
		ID:          c.ID,
		Kind:        basetypes.KindContract,
		Name:        c.ID,
		FilePath:    c.FilePath,
		Language:    "contract",
		RepoPrefix:  c.RepoPrefix,
		WorkspaceID: c.EffectiveWorkspace(),
		ProjectID:   c.EffectiveProject(),
		Meta: map[string]any{
			"type":          string(c.Type),
			"role":          string(c.Role),
			"symbol_id":     c.SymbolID,
			"line":          c.Line,
			"confidence":    c.Confidence,
			"contract_meta": c.Meta,
		},
	}
	g.AddNode(node)

	if c.SymbolID == "" {
		return
	}
	// 检查 edge 是否已存在
	for _, existing := range g.GetOutEdges(c.SymbolID) {
		if existing.Kind == basetypes.EdgeConsumes && existing.To == c.ID {
			return
		}
	}
	edgeKind := basetypes.EdgeConsumes
	if c.Role == RoleProvider {
		edgeKind = basetypes.EdgeProvides
	}
	g.AddEdge(&basetypes.Edge{
		From:       c.SymbolID,
		To:         c.ID,
		Kind:       edgeKind,
		SourceFile: c.FilePath,
		Line:       c.Line,
	})
}

// enrichContractNodesFromDataflow 从 EdgeArgOf 边的语义标签富化 Contract 节点的 Meta
func enrichContractNodesFromDataflow(g graphStore, edges []*basetypes.Edge) {
	if len(edges) == 0 {
		return
	}
	type semanticInfo struct {
		responseTypes []string
		requestTypes  []string
		queryKeys     []string
	}
	bySymbol := make(map[string]*semanticInfo)

	for _, e := range edges {
		if e.Kind != basetypes.EdgeArgOf || e.Meta == nil {
			continue
		}
		cat, _ := e.Meta[basetypes.MetaSemanticCategory].(string)
		if cat == "" {
			continue
		}
		fnID := ownerIDFromLocal(e.From)
		if fnID == "" {
			continue
		}
		si, ok := bySymbol[fnID]
		if !ok {
			si = &semanticInfo{}
			bySymbol[fnID] = si
		}
		switch cat {
		case "response_encode":
			if h, _ := e.Meta[basetypes.MetaHelper].(string); h != "" {
				si.responseTypes = append(si.responseTypes, h)
			}
		case "request_binding":
			if h, _ := e.Meta[basetypes.MetaHelper].(string); h != "" {
				si.requestTypes = append(si.requestTypes, h)
			}
		case "query_get", "form_value", "path_value", "header_value":
			if k, _ := e.Meta[basetypes.MetaQueryKey].(string); k != "" {
				si.queryKeys = append(si.queryKeys, k)
			}
		}
	}
	if len(bySymbol) == 0 {
		return
	}
	// 遍历图中所有 KindContract 节点，按 symbol_id 匹配
	for _, n := range g.GetAllNodes() {
		if n.Kind != basetypes.KindContract || n.Meta == nil {
			continue
		}
		sid, _ := n.Meta["symbol_id"].(string)
		si, ok := bySymbol[sid]
		if !ok {
			continue
		}
		cm, _ := n.Meta["contract_meta"].(map[string]any)
		if cm == nil {
			cm = map[string]any{}
			n.Meta["contract_meta"] = cm
		}
		if len(si.responseTypes) > 0 {
			cm["response_type"] = si.responseTypes[0]
			cm["schema_source"] = "extracted"
		}
		if len(si.requestTypes) > 0 {
			cm["request_type"] = si.requestTypes[0]
			cm["schema_source"] = "extracted"
		}
		if len(si.queryKeys) > 0 {
			cm["query_params"] = si.queryKeys
		}
	}
}

// synthesizeConsumerFromDataflow 从 http_client 语义边生成 consumer Contract 写入 graph
func synthesizeConsumerFromDataflow(g graphStore, nodes []*basetypes.Node, edges []*basetypes.Edge, filePath string) int {
	count := 0
	seen := make(map[string]struct{})
	for _, e := range edges {
		if e.Kind != basetypes.EdgeArgOf || e.Meta == nil {
			continue
		}
		cat, _ := e.Meta[basetypes.MetaSemanticCategory].(string)
		if cat != "http_client" {
			continue
		}
		fnID := ownerIDFromLocal(e.From)
		if fnID == "" {
			continue
		}
		helper, _ := e.Meta[basetypes.MetaHelper].(string)
		method := extractHTTPMethodFromHelper(helper)
		cid, _, _ := MakeHTTPContractID(method, "/")
		key := fnID + "::" + cid
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		c := &Contract{
			ID: cid, Type: ContractHTTP, Role: RoleConsumer,
			SymbolID: fnID, FilePath: filePath, Line: e.Line,
			Meta: map[string]any{"method": method, "framework": helper, "source": "dataflow"},
			Confidence: 0.7,
		}
		commitContractNode(g, c)
		count++
	}
	return count
}

// ownerIDFromLocal 从局部变量 ID 提取所属函数/方法 ID
func ownerIDFromLocal(localID string) string {
	if idx := indexOf(localID, "#local:"); idx > 0 {
		return localID[:idx]
	}
	if idx := indexOf(localID, "#param:"); idx > 0 {
		return localID[:idx]
	}
	return ""
}

func indexOf(s, substr string) int {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return i
		}
	}
	return -1
}
