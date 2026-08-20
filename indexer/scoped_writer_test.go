package indexer

import (
	"testing"

	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
)

// TestNormalizeScopedNodePreservesCanonicalMethodIdentity verifies that scope repair keeps ID extensions such as Method.
func TestNormalizeScopedNodePreservesCanonicalMethodIdentity(t *testing.T) {
	node := &basetypes.Node{
		ID:       basetypes.ToNode{NodeKind: basetypes.KindMethod, Name: "*.Query", Method: "Query", Language: basetypes.LanguageGo, IsResolved: true}.ToNodeID(),
		Kind:     basetypes.KindMethod,
		Name:     "*.Query",
		Language: basetypes.LanguageGo,
	}

	if err := normalizeScopedNode(node, "repo", "workspace"); err != nil {
		t.Fatalf("normalizeScopedNode() error = %v", err)
	}
	scopeID, err := scope.BuildScopeID("workspace", "repo", ".")
	if err != nil {
		t.Fatalf("BuildScopeID() error = %v", err)
	}
	parsed := basetypes.ParseToNode(node.ID)
	if parsed.Method != "Query" {
		t.Fatalf("normalized method identity = %q, want Query", parsed.Method)
	}
	if parsed.ScopeID != scopeID {
		t.Fatalf("normalized scope = %q, want %q", parsed.ScopeID, scopeID)
	}
}
