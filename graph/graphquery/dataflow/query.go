// Package dataflow provides canonical data-flow edge queries over graph readers.
package dataflow

import (
	"context"
	"fmt"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/graphquery"
	querypolicy "github.com/winezer0/codeindex/graph/graphquery/policy"
	"github.com/winezer0/parser/basetypes"
)

const defaultMaxEdges = 10000

// Result contains data-flow edges and bounded-query diagnostics.
type Result struct {
	Edges      []*basetypes.Edge
	Truncation graphquery.Truncation
}

// OutEdges returns canonical and compatibility data-flow edges leaving nodeID.
func OutEdges(ctx context.Context, reader graph_store.ContextQueryReader, nodeID string, budget querypolicy.Budget) (Result, error) {
	if ctx == nil {
		return Result{}, graph_store.ErrNilContext
	}
	if reader == nil {
		return Result{}, graph_store.ErrContextReaderUnavailable
	}
	fullReader, ok := reader.(graph_store.ContextReader)
	if !ok {
		return Result{}, graph_store.ErrContextReaderUnavailable
	}
	maxEdges := budget.MaxEdges
	if maxEdges <= 0 {
		maxEdges = defaultMaxEdges
	}
	contextEdges, err := ContextEdges(ctx, fullReader, nodeID, maxEdges)
	if err != nil {
		return Result{}, fmt.Errorf("query data-flow context: %w", err)
	}
	allowed := make(map[string]struct{}, len(contextEdges))
	for _, edge := range contextEdges {
		if edge.From == nodeID {
			allowed[edgeKey(edge.From, edge.To, edge.Kind)] = struct{}{}
		}
	}
	edges, err := graph_store.ReadOutEdgesStrict(ctx, reader, nodeID)
	if err != nil {
		return Result{}, err
	}
	filtered := make([]*basetypes.Edge, 0, len(allowed))
	for _, edge := range edges {
		if edge == nil {
			continue
		}
		_, canonical := allowed[edgeKey(edge.From, edge.To, edge.Kind)]
		if canonical || directFlowKind(edge.Kind) {
			filtered = append(filtered, edge)
		}
	}
	result := Result{Edges: filtered, Truncation: graphquery.Truncation{ScannedEdges: len(edges)}}
	if len(filtered) > maxEdges {
		result.Edges = filtered[:maxEdges]
		result.Truncation.Truncated = true
		result.Truncation.Reasons = []string{graphquery.TruncationMaxEdges}
	}
	return result, nil
}

// ContextEdges returns direct and compatibility data-flow edges discovered
// from one symbol's local parameter, member, and definition context.
func ContextEdges(ctx context.Context, reader graph_store.ContextReader, nodeID string, limit int) ([]*basetypes.Edge, error) {
	if limit <= 0 {
		limit = defaultMaxEdges
	}
	inEdges, err := graph_store.ReadInEdgesStrict(ctx, reader, nodeID)
	if err != nil {
		return nil, err
	}
	outEdges, err := graph_store.ReadOutEdgesStrict(ctx, reader, nodeID)
	if err != nil {
		return nil, err
	}
	result := collectContextDataflow(inEdges, outEdges, limit)
	if len(result) >= limit {
		return result, nil
	}
	for _, edge := range inEdges {
		if edge == nil || (edge.Kind != basetypes.EdgeParamOf && edge.Kind != basetypes.EdgeMemberOf) {
			continue
		}
		contextEdges, err := readContextDataflow(ctx, reader, edge.From, limit-len(result))
		if err != nil {
			return nil, err
		}
		result = append(result, contextEdges...)
		if len(result) >= limit {
			return result[:limit], nil
		}
	}
	for _, edge := range outEdges {
		if edge == nil || edge.Kind != basetypes.EdgeDefines {
			continue
		}
		contextEdges, err := readContextDataflow(ctx, reader, edge.To, limit-len(result))
		if err != nil {
			return nil, err
		}
		result = append(result, contextEdges...)
		if len(result) >= limit {
			return result[:limit], nil
		}
	}
	return result, nil
}

func readContextDataflow(ctx context.Context, reader graph_store.ContextReader, nodeID string, limit int) ([]*basetypes.Edge, error) {
	inEdges, err := graph_store.ReadInEdgesStrict(ctx, reader, nodeID)
	if err != nil {
		return nil, err
	}
	outEdges, err := graph_store.ReadOutEdgesStrict(ctx, reader, nodeID)
	if err != nil {
		return nil, err
	}
	return collectContextDataflow(inEdges, outEdges, limit), nil
}

func collectContextDataflow(inEdges, outEdges []*basetypes.Edge, limit int) []*basetypes.Edge {
	result := make([]*basetypes.Edge, 0, limit)
	for _, edges := range [][]*basetypes.Edge{inEdges, outEdges} {
		for _, edge := range edges {
			if edge == nil || !isDataflowKind(edge.Kind) {
				continue
			}
			result = append(result, edge)
			if len(result) >= limit {
				return result
			}
		}
	}
	return result
}

func isDataflowKind(kind basetypes.EdgeKind) bool {
	switch kind {
	case basetypes.EdgeValueFlow, basetypes.EdgeArgOf, basetypes.EdgeReturnsTo:
		return true
	default:
		return false
	}
}

// edgeKey returns a collision-safe identity for an edge triple.
func edgeKey(from, to string, kind basetypes.EdgeKind) string {
	return from + "\x00" + to + "\x00" + string(kind)
}

// directFlowKind reports semantic direct-flow relations exposed to consumers.
func directFlowKind(kind basetypes.EdgeKind) bool {
	return kind == basetypes.EdgeReads || kind == basetypes.EdgeReturns
}
