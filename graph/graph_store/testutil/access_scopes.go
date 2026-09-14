package testutil

import (
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/modelutils/callable"
)

// MaterializeParserAccessScopes prepares isolated parser fixtures without invoking the Indexer.
func MaterializeParserAccessScopes(node *basetypes.Node) {
	if node == nil || node.ScopeID != "" || node.AccessScopeState != basetypes.AccessScopeStateParsed {
		return
	}
	node.AccessScopeState = basetypes.AccessScopeStateComplete
	for _, boundary := range callable.AccessScopes(node) {
		if boundary.Scope != basetypes.AccessScopeUnrestricted && (boundary.Identity == "" || (boundary.Scope == basetypes.AccessScopeDirectorySubtree && boundary.Root == "")) {
			node.AccessScopeState = basetypes.AccessScopeStateIncomplete
			return
		}
	}
}

// MaterializeParserNodes prepares all nodes in an isolated parser fixture.
func MaterializeParserNodes(nodes []*basetypes.Node) {
	for _, node := range nodes {
		MaterializeParserAccessScopes(node)
	}
}
