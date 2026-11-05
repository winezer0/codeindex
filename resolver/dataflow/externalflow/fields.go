package externalflow

import (
	"context"
	"strings"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/modelutils/graphcopy"
)

// loadFields indexes only actual missing-definition reads, never arbitrary structural access edges.
func (pass *materializer) loadFields(ctx context.Context) error {
	if pass.fields != nil {
		return nil
	}
	pass.fields = map[string][]*basetypes.Edge{}
	edges, err := graph_store.ReadEdgesByKindStrict(ctx, pass.graph, basetypes.EdgeValueFlow)
	if err != nil {
		return err
	}
	for edge := range edges {
		if edge.Meta[basetypes.MetaValueAssumption] == basetypes.ValueAssumptionOpaqueField {
			pass.fields[edge.From] = append(pass.fields[edge.From], edge)
		}
	}
	return nil
}

// defineField replaces one instance's unknown read only when its exact external result field is modeled.
func (pass *materializer) defineField(ctx context.Context, call *basetypes.Edge, object, field string, model *basetypes.ContentModel) error {
	if err := pass.loadFields(ctx); err != nil {
		return err
	}
	for _, fallback := range pass.fields[object] {
		if fallback.Meta[basetypes.MetaCallerCallable] != call.From || !contentFieldMatches(fallback.Meta, field) {
			continue
		}
		if fallback.SourceFile != call.SourceFile || fallback.Line < call.Line || fallback.Line == call.Line && fallback.SourceCol <= call.SourceCol {
			continue
		}
		valid, err := pass.validValues(ctx, call.From, object, fallback.To)
		if err != nil {
			return err
		}
		if !valid {
			continue
		}
		if err := pass.admit(call.From); err != nil {
			return err
		}
		edge := graphcopy.CloneEdge(fallback)
		edge.Meta = modelMetadata(edge.Meta, model)
		if _, err := pass.graph.RemoveEdgesByKeyContext(ctx, []basetypes.EdgeKey{basetypes.EdgeKeyOf(fallback)}); err != nil {
			return err
		}
		if err := pass.graph.AddEdgeContext(ctx, edge); err != nil {
			return err
		}
		if err := pass.dischargeRead(ctx, fallback); err != nil {
			return err
		}
	}
	return nil
}

// contentFieldMatches accepts actual field paths or exact single-property string keys, never dynamic keys.
func contentFieldMatches(meta map[string]any, field string) bool {
	if actual, _ := meta[basetypes.MetaFieldPath].(string); actual != "" {
		return actual == field
	}
	if field == "" || strings.Contains(field, ".") || meta[basetypes.MetaContainerKeyState] != basetypes.ValueKeyKnown {
		return false
	}
	identity, _ := meta[basetypes.MetaContainerKey].(string)
	key := basetypes.ValueKeyFromIdentity(identity)
	return key.Kind == basetypes.ValueKeyString && key.Value == field
}

// dischargeRead removes only original missing-definition diagnostics for the proven operation.
func (pass *materializer) dischargeRead(ctx context.Context, edge *basetypes.Edge) error {
	incoming, err := graph_store.ReadInEdgesStrict(ctx, pass.graph, edge.To)
	if err != nil {
		return err
	}
	for _, alternative := range incoming {
		if alternative.Kind == basetypes.EdgeValueFlow && alternative.Meta[basetypes.MetaValueAssumption] == basetypes.ValueAssumptionOpaqueField {
			return nil
		}
	}
	return pass.dischargeOperation(ctx, edge, basetypes.GapValueDefinitionMissing)
}

// dischargeOperation removes only an exact original operation after its evidence has been materialized.
func (pass *materializer) dischargeOperation(ctx context.Context, edge *basetypes.Edge, code string) error {
	nodes, ok := pass.files[edge.SourceFile]
	if !ok {
		var err error
		nodes, err = pass.graph.GetFileNodesContext(ctx, edge.SourceFile)
		if err != nil {
			return err
		}
		pass.files[edge.SourceFile] = nodes
	}
	for _, node := range nodes {
		changed, err := basetypes.RemoveValueFlowDiagnostic(node, basetypes.StageDiagnostic{Code: code,
			FilePath: edge.SourceFile, Symbol: basetypes.DataflowFactFromEdge(edge).CallerCallable, NodeID: edge.To, Line: edge.Line, Column: edge.SourceCol})
		if err != nil {
			return err
		}
		if changed {
			if err := pass.graph.AddNodeContext(ctx, node); err != nil {
				return err
			}
		}
	}
	return nil
}
