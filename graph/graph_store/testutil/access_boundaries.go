package testutil

import "github.com/winezer0/parser/basetypes"

// MaterializeParserAccessBoundaries prepares isolated parser fixtures without invoking the Indexer.
func MaterializeParserAccessBoundaries(node *basetypes.Node) {
	if node == nil || node.ScopeID != "" || node.AccessBoundaryState != basetypes.AccessBoundaryStateParsed {
		return
	}
	node.AccessBoundaryState = basetypes.AccessBoundaryStateComplete
	for _, boundary := range basetypes.AccessBoundaries(node) {
		if boundary.Scope != basetypes.AccessScopeUnrestricted && (boundary.Identity == "" || (boundary.Scope == basetypes.AccessScopeDirectorySubtree && boundary.Root == "")) {
			node.AccessBoundaryState = basetypes.AccessBoundaryStateIncomplete
			return
		}
	}
}
