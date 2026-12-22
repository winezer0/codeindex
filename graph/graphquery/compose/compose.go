// Package compose wires graph-query capabilities without adding forwarding APIs.
package compose

import (
	"context"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/graphquery"
	"github.com/winezer0/codeindex/graph/graphquery/seed"
	"github.com/winezer0/codeindex/graph/graphquery/traverse"
)

// NewEngine assembles the default traversal, call-path, and seed capabilities.
func NewEngine(ctx context.Context, reader graph_store.ContextQueryReader, options ...traverse.EngineOption) (*graphquery.QueryEngine, error) {
	traversal, err := traverse.NewEngine(ctx, reader, options...)
	if err != nil {
		return nil, err
	}
	seeds := seed.NewService(reader, traversal)
	return graphquery.NewQueryEngine(traversal, seeds), nil
}
