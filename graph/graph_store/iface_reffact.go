package graph_store

import "context"

// RefFactsWriter is the reference-relationship fact-data write interface (optional extension).
// Independently persists code-reference-relationship data from single-file parsing into a dedicated auxiliary data table.
// Design philosophy is consistent with the symbol-fingerprint and file-modification-time interfaces: empty input performs no operation.
type RefFactsWriter interface {
	// BulkSetRefFacts batch-writes code-reference-relationship data for the specified repository.
	BulkSetRefFactsContext(context.Context, string, []RefFact) error
	// DeleteRefFactsByFiles batch-deletes reference-relationship data by file path.
	DeleteRefFactsByFilesContext(context.Context, string, []string) error
}

// RefFactsReader is the code-reference-relationship data read interface, used in tandem with RefFactsWriter.
// Reads persisted reference data for specified source files; when the file list is empty, reads all data for the repository, used for auditing and diff comparison.
type RefFactsReader interface {
	// LoadRefFactsByFiles batch-loads reference-relationship data by file path.
	LoadRefFactsByFilesContext(context.Context, string, []string) ([]RefFact, error)

	// LoadRefFactsByTargets performs a reverse query: given target node IDs, queries all reference data pointing to those nodes, grouped by source file path.
	// Purpose: persistently answers "which files reference a given code symbol".
	// Scenario: after a target file is re-indexed, in-memory live incoming-edge relationships are cleared, but this auxiliary data is retained;
	// during incremental parsing, this historical data can be used to recover all referencing files.
	// When input is empty, returns an empty (non-nil) map.
	LoadRefFactsByTargetsContext(context.Context, string, []string) (map[string][]RefFact, error)
}
