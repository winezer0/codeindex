package graph_sqlite

import (
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

func completeTestImportBindings(bindings []graph_store.ImportBinding) []graph_store.ImportBinding {
	for i := range bindings {
		if bindings[i].ResolutionSource == "" {
			bindings[i].ResolutionSource = basetypes.ImportBindingSourceParserHeuristic
		}
		if bindings[i].ImportSiteID == "" {
			bindings[i].ImportSiteID = basetypes.BuildImportSiteID(bindings[i].ResolutionSource, bindings[i].FilePath, bindings[i].StartLine, bindings[i].StartCol)
		}
	}
	return bindings
}
