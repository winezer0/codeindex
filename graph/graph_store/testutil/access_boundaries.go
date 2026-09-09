package testutil

import (
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/languages/langutils/callable"
)

// MaterializeParserAccessBoundaries prepares isolated parser fixtures without invoking the Indexer.
func MaterializeParserAccessBoundaries(node *basetypes.Node) {
	if node == nil || node.ScopeID != "" || node.AccessBoundaryState != basetypes.AccessBoundaryStateParsed {
		return
	}
	node.AccessBoundaryState = basetypes.AccessBoundaryStateComplete
	for _, boundary := range callable.AccessBoundaries(node) {
		if boundary.Scope != basetypes.AccessScopeUnrestricted && (boundary.Identity == "" || (boundary.Scope == basetypes.AccessScopeDirectorySubtree && boundary.Root == "")) {
			node.AccessBoundaryState = basetypes.AccessBoundaryStateIncomplete
			return
		}
	}
}

// MaterializeParserNodes prepares all nodes in an isolated parser fixture.
func MaterializeParserNodes(nodes []*basetypes.Node) {
	for _, node := range nodes {
		MaterializeParserAccessBoundaries(node)
	}
}
