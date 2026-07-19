package indexer3

import (
	"github.com/winezer0/codeindex/contracts3"
	"github.com/winezer0/codeindex/contracts3/synthesis"
	"github.com/winezer0/parser/basetypes"
)

// synthesizeContracts synthesizes Contract nodes from parser events + regex fallback.
func (idx *Indexer3) synthesizeContracts(filePath string, src []byte, result *basetypes.ExtractionResult) {
	if idx.contractRegistry == nil {
		return
	}

	// 1. Parser events → Contract (AST precise, priority)
	if result != nil {
		synthesis.Synthesize(idx.graph, filePath)
	}

	// 2. Regex fallback (multi-language / config files)
	for _, c := range contracts3.ExtractAll(filePath, src, idx.graph) {
		synthesis.CommitContract(idx.graph, &c)
	}

	// 3. Sync registry from graph
	for _, n := range idx.graph.AllNodes() {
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
	if v, ok := n.Meta[basetypes.MetaType].(string); ok {
		c.Type = contracts3.ContractType(v)
	}
	if v, ok := n.Meta[basetypes.MetaRole].(string); ok {
		c.Role = contracts3.Role(v)
	}
	if v, ok := n.Meta[basetypes.MetaSymbolID].(string); ok {
		c.SymbolID = v
	}
	if v, ok := n.Meta[basetypes.MetaLine].(int); ok {
		c.Line = v
	} else if v, ok := n.Meta[basetypes.MetaLine].(int64); ok {
		c.Line = int(v)
	}
	if v, ok := n.Meta[basetypes.MetaConfidence].(float64); ok {
		c.Confidence = v
	}
	if v, ok := n.Meta[basetypes.MetaContractMeta].(map[string]any); ok {
		c.Meta = v
	}
	return c
}
