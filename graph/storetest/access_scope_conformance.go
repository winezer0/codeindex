package storetest

import (
	"errors"
	"testing"

	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/modelutils/callable"
)

// testAccessScopeStateContract verifies identical state handling across graph backends.
func testAccessScopeStateContract(t *testing.T, factory Factory) {
	t.Helper()
	store := newConformanceStore(t, factory)
	parsed := &basetypes.Node{ID: "parsed", AccessScopeState: basetypes.AccessScopeStateParsed}
	if err := store.AddNodeContext(conformanceContext, parsed); !errors.Is(err, callable.ErrAccessScopeStateInvalid) {
		t.Fatalf("parsed state error = %v", err)
	}
	incomplete := &basetypes.Node{ID: "incomplete", AccessScopeState: basetypes.AccessScopeStateIncomplete, AccessScopes: []basetypes.AccessScopeFact{{Scope: basetypes.AccessScopeAssembly, Origin: basetypes.AccessScopeOriginDeclaration}}}
	if err := store.AddNodeContext(conformanceContext, incomplete); err != nil {
		t.Fatalf("incomplete state rejected: %v", err)
	}
}
