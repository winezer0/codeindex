// Package synthesis combines file-level supplementary extraction results into contract nodes and edges.
package synthesis

import (
	"path/filepath"

	"github.com/winezer0/codeindex/separser/contractmodel"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/graphrelations"
)

// Append converts Contract to KindContract node and local file provides/consumes edges.
// Parameter result is the current file parsing result, contracts are the extracted contracts; no return value, directly appended to result.
func Append(result *basetypes.ExtractionResult, contracts []contractmodel.Contract) {
	if result == nil {
		return
	}
	for i := range contracts {
		appendOne(result, contracts[i])
	}
	graphrelations.DeriveRouteDispatches(result)
}

func appendOne(result *basetypes.ExtractionResult, c contractmodel.Contract) {
	c.FilePath = filepath.ToSlash(c.FilePath)
	if c.ID == "" {
		return
	}
	result.AddNode(contractNode(c))
	for _, edge := range contractSymbolEdges(c) {
		result.AddEdge(edge)
	}
}
