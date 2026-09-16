package shadow

import (
	"context"
	"os"
	"strconv"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

const (
	defaultMaxFileCount = 500000
	defaultDrainBatch   = 100000
	minDrainBatch       = 1000
	maxDrainBatch       = 1000000
)

// MaxFileCount returns the file threshold for using a shadow graph.
func MaxFileCount() int {
	if value, err := strconv.Atoi(os.Getenv("GORTEX_SHADOW_MAX_FILES")); err == nil && value > 0 {
		return value
	}
	return defaultMaxFileCount
}

// DrainBatch returns the bounded batch size used when publishing a shadow graph.
func DrainBatch() int {
	value, err := strconv.Atoi(os.Getenv("GORTEX_SHADOW_BATCH_SIZE"))
	if err != nil || value < minDrainBatch || value > maxDrainBatch {
		return defaultDrainBatch
	}
	return value
}

// FlushBatch writes a bounded shadow batch using backend transaction support when available.
func FlushBatch(ctx context.Context, graph graph_store.MutationWriter, writer graph_store.ShadowBatchWriter, nodes []*basetypes.Node, edges []*basetypes.Edge) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if writer != nil {
		return writer.AddShadowBatchContext(ctx, nodes, edges)
	}
	return graph.AddBatchContext(ctx, nodes, edges)
}
