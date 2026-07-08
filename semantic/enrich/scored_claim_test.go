package enrich

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/parser/basetypes"
)

func TestClaimBestStubCandidate_UniqueHighestScore(t *testing.T) {
	g := graph_memory.New()
	g.AddEdge(&basetypes.Edge{From: "main.c::main", To: "unresolved::run", Kind: basetypes.EdgeCalls, Line: 12})
	g.AddEdge(&basetypes.Edge{From: "main.c::main", To: "unresolved::other", Kind: basetypes.EdgeCalls, Line: 12})

	claimed := ClaimBestStubCandidate(g, ClaimSpec{
		FromID:      "main.c::main",
		Kind:        basetypes.EdgeCalls,
		NewTargetID: "func_call.c::run",
		Line:        12,
	})
	require.NotNil(t, claimed)
	require.Equal(t, "func_call.c::run", claimed.To)
}

func TestClaimBestStubCandidate_AmbiguousTopScoreReturnsNil(t *testing.T) {
	g := graph_memory.New()
	g.AddEdge(&basetypes.Edge{From: "main.c::main", To: "unresolved::run", Kind: basetypes.EdgeCalls, Line: 12})
	g.AddEdge(&basetypes.Edge{From: "main.c::main", To: "external::run", Kind: basetypes.EdgeCalls, Line: 12})

	claimed := ClaimBestStubCandidate(g, ClaimSpec{
		FromID:      "main.c::main",
		Kind:        basetypes.EdgeCalls,
		NewTargetID: "func_call.c::run",
		Line:        12,
	})
	require.Nil(t, claimed)
}

func TestClaimBestStubCandidate_LineMismatchReturnsNil(t *testing.T) {
	g := graph_memory.New()
	g.AddEdge(&basetypes.Edge{From: "main.c::main", To: "unresolved::run", Kind: basetypes.EdgeCalls, Line: 20})

	claimed := ClaimBestStubCandidate(g, ClaimSpec{
		FromID:      "main.c::main",
		Kind:        basetypes.EdgeCalls,
		NewTargetID: "func_call.c::run",
		Line:        12,
	})
	require.Nil(t, claimed)
}
