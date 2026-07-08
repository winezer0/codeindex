package contracts

import (
	"github.com/winezer0/codeindex/parser/basetypes"
)

// Extractor analyses source files and produces Contract values.
type Extractor interface {
	// Extract scans the source of a single file and returns any contracts found.
	// nodes and edges provide graph context so the extractor can resolve the
	// nearest enclosing symbol for each match.
	Extract(filePath string, src []byte, nodes []*basetypes.Node, edges []*basetypes.Edge) []Contract

	// SupportedLanguages returns the set of languages this extractor handles.
	SupportedLanguages() []string
}

// TreeAwareExtractor is an optional capability extractors implement
// when they want to consume the file's tree-sitter parse tree (for
// AST-based handler-body enrichment) instead of regex over source
// bytes. The orchestrator type-asserts and dispatches to ExtractWithTree
// when both the extractor and the parse tree are available.
//
// Phase 1 of spec-contract-extraction.md ships only HTTPExtractor as
// tree-aware. Other extractors fall back to Extract() unchanged.
type TreeAwareExtractor interface {
	Extractor
	ExtractWithTree(
		filePath string,
		src []byte,
		nodes []*basetypes.Node,
		edges []*basetypes.Edge,
		tree *basetypes.ParseTree,
	) []Contract
}
