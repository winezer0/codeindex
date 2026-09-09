package storetest

import (
	"errors"
	"testing"

	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/languages/langutils/callable"
)

// testAccessBoundaryStateContract verifies identical state handling across graph backends.
func testAccessBoundaryStateContract(t *testing.T, factory Factory) {
	t.Helper()
	store := newConformanceStore(t, factory)
	parsed := &basetypes.Node{ID: "parsed", AccessBoundaryState: basetypes.AccessBoundaryStateParsed}
	if err := store.AddNodeContext(conformanceContext, parsed); !errors.Is(err, callable.ErrAccessBoundaryStateInvalid) {
		t.Fatalf("parsed state error = %v", err)
	}
	incomplete := &basetypes.Node{ID: "incomplete", AccessBoundaryState: basetypes.AccessBoundaryStateIncomplete, AccessBoundaries: []basetypes.AccessBoundaryFact{{Scope: basetypes.AccessScopeAssembly, Origin: basetypes.AccessBoundaryOriginDeclaration}}}
	if err := store.AddNodeContext(conformanceContext, incomplete); err != nil {
		t.Fatalf("incomplete state rejected: %v", err)
	}
}
