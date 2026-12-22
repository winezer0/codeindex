package calltarget

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/parser/basetypes"
)

func TestSupersedeInterfaceCallAtSiteRemovesOnlyMatchingLSPDeclaration(t *testing.T) {
	interfaceMethod := &basetypes.Node{ID: "interface-run", Kind: basetypes.KindMethod}
	call := &basetypes.Edge{
		From: "caller", To: "concrete-run", Kind: basetypes.EdgeCalls,
		SourceFile: "src/caller.go", Line: 16, SourceCol: 9, Origin: basetypes.OriginASTResolved,
		Meta: map[string]any{basetypes.MetaCallSiteID: "call-site-1", basetypes.MetaOccurrenceID: "occurrence-1"},
	}
	stale := &basetypes.Edge{From: "caller", To: interfaceMethod.ID, Kind: basetypes.EdgeCalls, SourceFile: "src/caller.go", Line: 16, SourceCol: 9, Origin: basetypes.OriginLSPResolved}
	otherColumn := &basetypes.Edge{From: "caller", To: interfaceMethod.ID, Kind: basetypes.EdgeCalls, SourceFile: "src/caller.go", Line: 16, SourceCol: 24, Origin: basetypes.OriginLSPResolved}
	otherLine := &basetypes.Edge{From: "caller", To: interfaceMethod.ID, Kind: basetypes.EdgeCalls, SourceFile: "src/caller.go", Line: 17, SourceCol: 9, Origin: basetypes.OriginLSPResolved}
	otherTarget := &basetypes.Edge{From: "caller", To: "another-method", Kind: basetypes.EdgeCalls, SourceFile: "src/caller.go", Line: 16, SourceCol: 9, Origin: basetypes.OriginLSPResolved}
	nonLSP := &basetypes.Edge{From: "caller", To: interfaceMethod.ID, Kind: basetypes.EdgeCalls, SourceFile: "src/caller.go", Line: 16, SourceCol: 9, Origin: basetypes.OriginASTResolved, Meta: map[string]any{basetypes.MetaOccurrenceID: "other-occurrence"}}
	ctx := &ResolverContext{callsBySite: buildCallsiteIndex([]*basetypes.Edge{call, stale, otherColumn, otherLine, otherTarget, nonLSP})}

	ctx.supersedeInterfaceCallAtSite(interfaceMethod, call)

	require.True(t, ctx.isFilteredCall(stale), "same-site abstract LSP target is redundant after exact receiver resolution")
	require.False(t, ctx.isFilteredCall(otherColumn), "a separate call occurrence must remain")
	require.False(t, ctx.isFilteredCall(otherLine), "a separate call line must remain")
	require.False(t, ctx.isFilteredCall(otherTarget), "a different target must remain")
	require.False(t, ctx.isFilteredCall(nonLSP), "only the stale LSP abstraction is removed")
}

func TestSupersedeResolvedInterfaceCallScansLateLSPDeclaration(t *testing.T) {
	interfaceOwner := &basetypes.Node{ID: "runner-interface", Kind: basetypes.KindInterface}
	interfaceMethod := &basetypes.Node{ID: "interface-run", Kind: basetypes.KindMethod, Name: "Run"}
	concreteMethod := &basetypes.Node{ID: "concrete-run", Kind: basetypes.KindMethod, Name: "Run"}
	call := &basetypes.Edge{
		From: "caller", To: concreteMethod.ID, Kind: basetypes.EdgeCalls,
		SourceFile: "src/caller.go", Line: 16, SourceCol: 9, Origin: basetypes.OriginASTResolved,
		Meta: map[string]any{
			basetypes.MetaResolverReason:     basetypes.ResolverReasonTypedReceiver,
			basetypes.MetaReceiverEvidence:   basetypes.ReceiverEvidenceTyped,
			basetypes.MetaCallReceiverValues: []string{"runner"},
		},
	}
	stale := &basetypes.Edge{From: "caller", To: interfaceMethod.ID, Kind: basetypes.EdgeCalls, SourceFile: "src/caller.go", Line: 16, SourceCol: 9, Origin: basetypes.OriginLSPResolved}
	ctx := &ResolverContext{
		edges:          []*basetypes.Edge{call, stale},
		nodeByID:       map[string]*basetypes.Node{interfaceOwner.ID: interfaceOwner, interfaceMethod.ID: interfaceMethod, concreteMethod.ID: concreteMethod},
		outEdgesByNode: map[string][]*basetypes.Edge{interfaceMethod.ID: {{From: interfaceMethod.ID, To: interfaceOwner.ID, Kind: basetypes.EdgeMemberOf}}},
		callsBySite:    buildCallsiteIndex([]*basetypes.Edge{call, stale}),
	}

	ctx.supersedeResolvedInterfaceCalls()

	require.True(t, ctx.isFilteredCall(stale), "late abstract LSP target must be removed by the post-enrichment resolver pass")
}
