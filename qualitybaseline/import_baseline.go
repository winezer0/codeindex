package qualitybaseline

import (
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/graphquery/importbinding"
	"github.com/winezer0/parser/basetypes"
)

// ImportBaseline summarizes binding-derived projections and import-binding coverage.
type ImportBaseline struct {
	ImportRelationCount       int            `json:"import_relation_count"`
	ReExportRelationCount     int            `json:"re_export_relation_count"`
	ModuleDependencyEdgeCount int            `json:"module_dependency_edge_count"`
	BindingCount              int            `json:"binding_count"`
	BindingKinds              map[string]int `json:"binding_kinds"`
	BindingResolutionStates   map[string]int `json:"binding_resolution_states"`
}

// SummarizeImports builds deterministic counters from one graph and its import bindings.
func SummarizeImports(_ []*basetypes.Node, edges []*basetypes.Edge, bindings []graph_store.ImportBinding) ImportBaseline {
	report := ImportBaseline{
		BindingKinds:            make(map[string]int),
		BindingResolutionStates: make(map[string]int),
	}
	for _, edge := range edges {
		if edge == nil {
			continue
		}
		if edge.Kind == basetypes.EdgeDependsOnModule {
			report.ModuleDependencyEdgeCount++
		}
	}
	for _, binding := range bindings {
		report.BindingCount++
		report.BindingKinds[binding.BindingKind]++
		report.BindingResolutionStates[basetypes.ResolutionStateName(binding.ResolutionState)]++
	}
	for _, relation := range importbinding.ProjectRelations(bindings) {
		if relation.Kind == importbinding.RelationReExports {
			report.ReExportRelationCount++
		} else {
			report.ImportRelationCount++
		}
	}
	return report
}
