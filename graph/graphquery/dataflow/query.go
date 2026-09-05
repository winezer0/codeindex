// Package dataflow provides canonical data-flow edge queries over graph readers.
package dataflow

import (
	"context"
	"fmt"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/graphquery"
	codequery "github.com/winezer0/codeindex/tools/queryserv"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

const defaultMaxEdges = 10000

// Result contains data-flow edges and bounded-query diagnostics.
type Result struct {
	Edges      []*basetypes.Edge
	Truncation graphquery.Truncation
}

// OutEdges returns canonical and compatibility data-flow edges leaving nodeID.
func OutEdges(ctx context.Context, reader graph_store.ContextQueryReader, nodeID string, budget graphquery.Budget) (Result, error) {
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
	service, err := codequery.NewService(fullReader)
	if err != nil {
		return Result{}, err
	}
	maxEdges := budget.MaxEdges
	if maxEdges <= 0 {
		maxEdges = defaultMaxEdges
	}
	contextResult, err := service.GetSymbolContext(ctx, toolscontract.SymbolContextRequest{ID: nodeID, MaxEdges: maxEdges})
	if err != nil {
		return Result{}, fmt.Errorf("query data-flow context: %w", err)
	}
	allowed := make(map[string]struct{}, len(contextResult.DataFlows))
	for _, edge := range contextResult.DataFlows {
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

// edgeKey returns a collision-safe identity for an edge triple.
func edgeKey(from, to string, kind basetypes.EdgeKind) string {
	return from + "\x00" + to + "\x00" + string(kind)
}

// directFlowKind reports semantic direct-flow relations exposed to consumers.
func directFlowKind(kind basetypes.EdgeKind) bool {
	return kind == basetypes.EdgeReads || kind == basetypes.EdgeReturns
}
