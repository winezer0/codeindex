package indexer3

import (
	"github.com/winezer0/codeindex/contracts3"
	"github.com/winezer0/codeindex/contracts3/synthesis"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// graphBridge adapts graph_store.Store for synthesis.GraphStore
type graphBridge struct{ g graph_store.Store }

func (b graphBridge) AddNode(n *basetypes.Node)               { b.g.AddNode(n) }
func (b graphBridge) AddEdge(e *basetypes.Edge)               { b.g.AddEdge(e) }
func (b graphBridge) GetNode(id string) *basetypes.Node       { return b.g.GetNode(id) }
func (b graphBridge) GetOutEdges(id string) []*basetypes.Edge { return b.g.GetOutEdges(id) }
func (b graphBridge) AllNodes() []*basetypes.Node             { return b.g.GetRepoNodes("") }
func (b graphBridge) AllEdges() []*basetypes.Edge             { return b.g.GetRepoEdges("") }

// synthesizeContracts synthesizes Contract nodes from parser events + regex fallback.
func (idx *Indexer3) synthesizeContracts(filePath string, src []byte, result *basetypes.ExtractionResult) {
	if idx.contractRegistry == nil {
		return
	}
	g := graphBridge{idx.graph}

	// 1. Parser events → Contract (AST precise, priority)
	if result != nil {
		synthesis.Synthesize(g, filePath)
	}

	// 2. Regex fallback (multi-language / config files)
	for _, c := range contracts3.ExtractAll(filePath, src, idx.graph) {
		synthesis.CommitContract(g, &c)
	}

	// 3. Sync registry from graph
	for _, n := range g.AllNodes() {
		if n.Kind == basetypes.KindContract {
			if c := contractFromNode(n); c.ID != "" {
				idx.contractRegistry.Add(c)
			}
		}
	}
}

func contractFromNode(n *basetypes.Node) contracts3.Contract {
	c := contracts3.Contract{ID: n.ID, FilePath: n.FilePath, RepoPrefix: n.RepoPrefix}
	if n.Meta == nil {
		return c
	}
	if v, ok := n.Meta["type"].(string); ok {
		c.Type = contracts3.ContractType(v)
	}
	if v, ok := n.Meta["role"].(string); ok {
		c.Role = contracts3.Role(v)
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
