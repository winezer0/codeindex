package externalflow

import (
	"context"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// callbackDeferredReceiverEffects preserves captures that an unknown nested receiver may retain for later calls.
func (pass *materializer) callbackDeferredReceiverEffects(ctx context.Context, registration Invocation, target string) error {
	call := registration.Call
	fact := basetypes.DataflowFactFromEdge(call)
	if call == nil || call.SourceFile == "" || fact.CallSiteID == "" || fact.OccurrenceID == "" {
		return nil
	}
	mayRepeat, err := pass.callbackOwnerMayRepeat(ctx, call.From)
	if err != nil {
		return err
	}
	captures, err := graph_store.ReadOutEdgesStrict(ctx, pass.graph, target)
	if err != nil {
		return err
	}
	for _, receiver := range basetypes.CallReceiverValues(call.Meta) {
		incoming, err := graph_store.ReadInEdgesStrict(ctx, pass.graph, receiver)
		if err != nil {
			return err
		}
		for _, read := range incoming {
			if read.Kind != basetypes.EdgeValueFlow || read.Meta[basetypes.MetaValueAccess] != basetypes.ValueAccessRead ||
				read.Meta[basetypes.MetaCallerCallable] != call.From || read.SourceFile != call.SourceFile || read.From == "" {
				continue
			}
			aliases, err := pass.callbackReceiverAliases(ctx, call, read.From)
			if err != nil {
				return err
			}
			for _, alias := range aliases {
				alias.mayRepeat = mayRepeat
				if err := pass.callbackAliasEffects(ctx, call, target, captures, alias); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

type callbackReceiverAlias struct {
	id        string
	line      int
	column    int
	mayRepeat bool
}

// callbackOwnerMayRepeat permits another iteration when loop evidence is present or unavailable.
func (pass *materializer) callbackOwnerMayRepeat(ctx context.Context, owner string) (bool, error) {
	node, err := graph_store.ReadNodeStrict(ctx, pass.graph, owner)
	if err != nil || node == nil {
		return true, err
	}
	switch depth := node.Meta[basetypes.MetaLoopDepth].(type) {
	case int:
		return depth != 0, nil
	case float64:
		return depth != 0, nil
	default:
		return true, nil
	}
}

// callbackReceiverAliases follows possible local value assignments without treating field reads as aliases.
func (pass *materializer) callbackReceiverAliases(ctx context.Context, call *basetypes.Edge, root string) ([]callbackReceiverAlias, error) {
	queue := []callbackReceiverAlias{{id: root}}
	seen := map[string]callbackReceiverAlias{root: {id: root}}
	for index := 0; index < len(queue); index++ {
		current := queue[index]
		if err := pass.admit(call.From); err != nil {
			return nil, err
		}
		edges, err := graph_store.ReadOutEdgesStrict(ctx, pass.graph, current.id)
		if err != nil {
			return nil, err
		}
		for _, edge := range edges {
			if edge.Kind != basetypes.EdgeValueFlow || edge.To == "" || edge.Meta[basetypes.MetaValueAccess] != nil || (edge.SourceFile != "" && edge.SourceFile != call.SourceFile) {
				continue
			}
			node, err := graph_store.ReadNodeStrict(ctx, pass.graph, edge.To)
			if err != nil {
				return nil, err
			}
			if node == nil || (node.Kind != basetypes.KindLocal && node.Kind != basetypes.KindParam) {
				continue
			}
			valid, err := pass.validValues(ctx, call.From, root, edge.To)
			if err != nil {
				return nil, err
			}
			if !valid {
				continue
			}
			next := callbackAliasPosition(current, edge)
			if prior, ok := seen[edge.To]; ok && !callbackAliasMayBeEarlier(next, prior) {
				continue
			}
			seen[edge.To] = next
			queue = append(queue, next)
		}
	}
	return queue, nil
}

// callbackAliasMayBeEarlier retains unknown source positions as possible earlier assignments.
func callbackAliasMayBeEarlier(next, prior callbackReceiverAlias) bool {
	if next.line == 0 {
		return prior.line != 0
	}
	if prior.line == 0 {
		return false
	}
	if next.line != prior.line {
		return next.line < prior.line
	}
	if next.column == 0 {
		return prior.column != 0
	}
	return prior.column > 0 && next.column < prior.column
}

// callbackAliasPosition retains the latest known assignment on a possible alias chain.
func callbackAliasPosition(current callbackReceiverAlias, edge *basetypes.Edge) callbackReceiverAlias {
	next := callbackReceiverAlias{id: edge.To, line: current.line, column: current.column}
	if edge.Line > current.line {
		next.line, next.column = edge.Line, edge.SourceCol
	} else if edge.Line == current.line && edge.Line > 0 {
		if edge.SourceCol == 0 || current.column == 0 {
			next.column = 0
		} else if edge.SourceCol > current.column {
			next.column = edge.SourceCol
		}
	}
	return next
}

// callbackAliasLater rejects only source-order relationships supported by both positions.
func callbackAliasLater(first, second callbackReceiverAlias) bool {
	return first.line > 0 && second.line > 0 && (first.line > second.line || first.line == second.line && first.column > 0 && second.column > 0 && first.column > second.column)
}

// callbackAliasEffects connects captures to later calls on a possible receiver alias.
func (pass *materializer) callbackAliasEffects(ctx context.Context, call *basetypes.Edge, target string, captures []*basetypes.Edge, alias callbackReceiverAlias) error {
	for _, later := range pass.stateReceivers[alias.id] {
		if later.Call == nil || later.Call.From != call.From || later.Call.SourceFile != call.SourceFile || !callbackAliasCanAffect(call, later.Call, alias) {
			continue
		}
		laterFact := basetypes.DataflowFactFromEdge(later.Call)
		if laterFact.CallSiteID == "" || laterFact.OccurrenceID == "" {
			continue
		}
		for _, capture := range captures {
			if capture.Kind != basetypes.EdgeCaptures {
				continue
			}
			for _, result := range later.Results {
				valid, err := pass.validValues(ctx, call.From, capture.To, result.To)
				if err != nil {
					return err
				}
				if !valid {
					continue
				}
				if err := pass.admit(call.From); err != nil {
					return err
				}
				edge := &basetypes.Edge{From: capture.To, To: result.To, Kind: basetypes.EdgeValueFlow,
					SourceFile: later.Call.SourceFile, Line: later.Call.Line, SourceCol: later.Call.SourceCol,
					Origin: basetypes.OriginASTInferred, Meta: callbackMetadata(result.Meta, target)}
				if err := pass.graph.AddEdgeContext(ctx, edge); err != nil {
					return err
				}
				if err := AddOpaqueDiagnostic(ctx, pass.graph, call, result.To); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// callbackAliasCanAffect excludes only proven later registrations or aliases outside loops.
func callbackAliasCanAffect(registration, use *basetypes.Edge, alias callbackReceiverAlias) bool {
	if alias.mayRepeat {
		return true
	}
	usePosition := callbackReceiverAlias{line: use.Line, column: use.SourceCol}
	registrationPosition := callbackReceiverAlias{line: registration.Line, column: registration.SourceCol}
	return !callbackAliasLater(registrationPosition, usePosition) && !callbackAliasLater(alias, usePosition)
}
