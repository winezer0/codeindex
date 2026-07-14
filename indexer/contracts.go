package indexer

import (
	"github.com/winezer0/codeindex/contracts2"
	"github.com/winezer0/codeindex/contracts2/http"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// graphBridge adapts graph_store.Store for contracts2.graphStore
type graphBridge struct{ g graph_store.Store }

func (b graphBridge) AddNode(n *basetypes.Node)              { b.g.AddNode(n) }
func (b graphBridge) AddEdge(e *basetypes.Edge)              { b.g.AddEdge(e) }
func (b graphBridge) GetNode(id string) *basetypes.Node       { return b.g.GetNode(id) }
func (b graphBridge) GetOutEdges(id string) []*basetypes.Edge { return b.g.GetOutEdges(id) }
func (b graphBridge) GetAllNodes() []*basetypes.Node          { return b.g.GetRepoNodes("") }
func (b graphBridge) GetAllEdges() []*basetypes.Edge          { return b.g.GetRepoEdges("") }

// synthesizeContracts 从 parser 产出 + regex 提取器合成 Contract 写入 graph。
func (idx *Indexer) synthesizeContracts(filePath string, src []byte, result *basetypes.ExtractionResult) {
	if idx.contractRegistry == nil {
		return
	}
	g := graphBridge{idx.graph}

	// 1. Parser 事件节点 → Contract（AST 精确，优先）
	if result != nil {
		contracts2.SynthesizeFromParser(g, filePath)
	}

	// 2. Regex 提取器兜底
	httpExt := &http.HTTPExtractor{ClientAliases: idx.config.HTTPClientAliases}
	for _, c := range httpExt.Extract(filePath, src, idx.graph) {
		contracts2.ContractFromExtractor(g, c)
	}
	for _, c := range contracts2.ExtractAll(filePath, src, idx.graph) {
		contracts2.ContractFromExtractor(g, c)
	}

	// 3. 同步 registry
	for _, n := range g.GetAllNodes() {
		if n.Kind == basetypes.KindContract {
			if c := contractFromNode(n); c.ID != "" {
				idx.contractRegistry.Add(c)
			}
		}
	}
}

// contractFromNode 从 KindContract graph 节点重建 Contract 结构体
func contractFromNode(n *basetypes.Node) contracts2.Contract {
	c := contracts2.Contract{ID: n.ID, FilePath: n.FilePath, RepoPrefix: n.RepoPrefix}
	if n.Meta == nil {
		return c
	}
	if v, ok := n.Meta["type"].(string); ok {
		c.Type = contracts2.ContractType(v)
	}
	if v, ok := n.Meta["role"].(string); ok {
		c.Role = contracts2.Role(v)
	}
	if v, ok := n.Meta["symbol_id"].(string); ok {
		c.SymbolID = v
	}
	if v, ok := n.Meta["line"].(int); ok {
		c.Line = v
	} else if v, ok := n.Meta["line"].(int64); ok {
		c.Line = int(v)
	}
	if v, ok := n.Meta["confidence"].(float64); ok {
		c.Confidence = v
	}
	if v, ok := n.Meta["contract_meta"].(map[string]any); ok {
		c.Meta = v
	}
	return c
}
