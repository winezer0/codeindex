package graph_store

import "context"

// ContextConstantValueWriter is the cancellation-aware constant value data write interface (optional
// extension capability). Specifically persists literal values (string/number) of
// constant-type nodes, stored independently indexed by node ID. Distinguished from
// traditional gob-encoded generic metadata: metadata cannot be indexed and requires
// decoding on each load, resulting in poor performance. The parser can quickly read
// the true constant value through this interface, enabling cross-file constant
// reference resolution. This interface's design philosophy is consistent with the
// ContextConstantValueWriter interface.
//
// rows: stores the corresponding literal text content keyed by constant node ID;
// empty input performs no operation.
// DeleteConstantValuesByFiles: batch-deletes constant data by file, used for file
// re-indexing and data eviction scenarios, ensuring persistent data stays
// synchronized with the in-memory graph's live state.
type ContextConstantValueWriter interface {
	// BulkSetConstantValues writes constant data for the specified repo in bulk.
	BulkSetConstantValuesContext(context.Context, string, []ConstantValueRow) error
	// DeleteConstantValuesByFiles batch-deletes the corresponding constant data by
	// file path.
	DeleteConstantValuesByFilesContext(context.Context, string, []string) error
}

// ContextConstantValueReader is the cancellation-aware constant value data read interface, corresponding to
// ContextConstantValueWriter's write capability. Queries the corresponding constant values
// for the given node ID list, returning a fresh map (node ID → constant text value).
// Node IDs with no matching data are automatically filtered; passing an empty list
// returns an empty map directly.
type ContextConstantValueReader interface {
	ConstantValuesByNodeIDsContext(context.Context, []string) (map[string]string, error)
}
