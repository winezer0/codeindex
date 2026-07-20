package indexer

import (
	"github.com/winezer0/codeindex/contracts/commit"
	"github.com/winezer0/codeindex/contracts/extract"
	"github.com/winezer0/parser/basetypes"
)

// extractContracts extracts file-local contracts and appends graph nodes/edges to result.
func (idx *Indexer) extractContracts(filePath, lang string, src []byte, result *basetypes.ExtractionResult, pc *basetypes.ParserContext) {
	if result == nil {
		return
	}
	contracts := extract.ExtractFile(extract.Input{
		FilePath: filePath,
		Source:   src,
		Language: lang,
		Nodes:    result.Nodes,
		Edges:    result.Edges,
		Context:  pc,
	}, nil)
	commit.Append(result, contracts)
}
