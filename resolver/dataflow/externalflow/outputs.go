package externalflow

import (
	"context"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/modelutils/graphcopy"
)

type outputSite struct{ owner, site, occurrence string }

// loadOutputs indexes actual post-call writes using the parser's original invocation identity.
func (pass *materializer) loadOutputs(ctx context.Context) error {
	if pass.outputs != nil {
		return nil
	}
	pass.outputs = map[outputSite][]*basetypes.Node{}
	nodes, err := graph_store.ReadNodesByKindStrict(ctx, pass.graph, basetypes.KindLocal)
	if err != nil {
		return err
	}
	for node := range nodes {
		if node.Meta[basetypes.MetaValueAccess] != basetypes.ValueAccessWrite || node.Meta[basetypes.MetaOutputArgument] == nil && node.Meta[basetypes.MetaOutputReceiver] != true {
			continue
		}
		owner, _ := node.Meta[basetypes.MetaCallerCallable].(string)
		site, _ := node.Meta[basetypes.MetaCallSiteID].(string)
		occurrence, _ := node.Meta[basetypes.MetaOccurrenceID].(string)
		if owner != "" && site != "" && occurrence != "" {
			pass.outputs[outputSite{owner, site, occurrence}] = append(pass.outputs[outputSite{owner, site, occurrence}], node)
		}
	}
	return nil
}

// transferOutput refines only the actual write for the selected output argument.
func (pass *materializer) transferOutput(ctx context.Context, invocation Invocation, effect basetypes.ContentEffect, model *basetypes.ContentModel) error {
	if err := pass.loadOutputs(ctx); err != nil {
		return err
	}
	fact := basetypes.DataflowFactFromEdge(invocation.Call)
	key := outputSite{invocation.Call.From, fact.CallSiteID, fact.OccurrenceID}
	for _, output := range pass.outputs[key] {
		position := basetypes.DataflowFactFromEdge(&basetypes.Edge{Meta: map[string]any{basetypes.MetaArgIndex: output.Meta[basetypes.MetaOutputArgument]}}).ArgIndex
		receiver := output.Meta[basetypes.MetaOutputReceiver] == true
		if receiver != (effect.To.Kind == basetypes.ContentPortReceiver) || !receiver && position != effect.To.Position {
			continue
		}
		if err := pass.refineOutputEffect(ctx, invocation, output, effect, model); err != nil {
			return err
		}
	}
	return nil
}

// refineOutput removes generic input alternatives only after adding the declared content input.
func (pass *materializer) refineOutput(ctx context.Context, invocation Invocation, output *basetypes.Node, position int, model *basetypes.ContentModel) error {
	return pass.refineOutputEffect(ctx, invocation, output, basetypes.ContentEffect{From: basetypes.ContentPort{Kind: basetypes.ContentPortArgument, Position: position}}, model)
}

// refineOutputEffect preserves partial-write uncertainty while refining only declared content input alternatives.
func (pass *materializer) refineOutputEffect(ctx context.Context, invocation Invocation, output *basetypes.Node, effect basetypes.ContentEffect, model *basetypes.ContentModel) error {
	sources, err := pass.effectSources(ctx, invocation, effect.From)
	if err != nil {
		return err
	}
	if len(sources) == 0 {
		return nil
	}
	for _, source := range sources {
		valid, err := pass.validValues(ctx, invocation.Call.From, source, output.ID)
		if err != nil {
			return err
		}
		if !valid {
			return nil
		}
	}
	if err := pass.admit(invocation.Call.From); err != nil {
		return err
	}
	incoming, err := graph_store.ReadInEdgesStrict(ctx, pass.graph, output.ID)
	if err != nil {
		return err
	}
	for _, edge := range incoming {
		if effect.Extent != "" || edge.Kind != basetypes.EdgeValueFlow || edge.Meta[basetypes.MetaValueAssumption] != basetypes.ValueAssumptionOpaqueOutput {
			continue
		}
		if _, err := pass.graph.RemoveEdgesByKeyContext(ctx, []basetypes.EdgeKey{basetypes.EdgeKeyOf(edge)}); err != nil {
			return err
		}
	}
	for _, source := range sources {
		edge := &basetypes.Edge{From: source, To: output.ID, Kind: basetypes.EdgeValueFlow, SourceFile: output.FilePath,
			Line: output.StartLine, SourceCol: output.StartCol, Origin: basetypes.OriginASTInferred, Meta: outputMetadata(output.Meta, model, effect)}
		if err := pass.graph.AddEdgeContext(ctx, edge); err != nil {
			return err
		}
	}
	output.Meta = outputMetadata(graphcopy.CloneMeta(output.Meta), model, effect)
	if err := pass.graph.AddNodeContext(ctx, output); err != nil {
		return err
	}
	if effect.Extent != "" {
		return nil
	}
	return pass.dischargeOperation(ctx, &basetypes.Edge{To: output.ID, SourceFile: output.FilePath, Line: output.StartLine, SourceCol: output.StartCol, Meta: output.Meta}, basetypes.GapOpaqueValueFlow)
}
