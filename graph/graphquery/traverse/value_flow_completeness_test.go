package traverse

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/analysiscontract"
	"github.com/winezer0/codeindex/graph/graph_memory"
	querypolicy "github.com/winezer0/codeindex/graph/graphquery/policy"
	"github.com/winezer0/parser/basetypes"
)

// TestPersistedValueFlowGap prevents an incomplete empty result from losing parser evidence.
func TestPersistedValueFlowGap(t *testing.T) {
	for _, reverse := range []bool{false, true} {
		t.Run(map[bool]string{false: "forward", true: "reverse"}[reverse], func(t *testing.T) {
			graph := graph_memory.New()
			require.NoError(t, graph.AddNodeContext(t.Context(), &basetypes.Node{ID: "source", Meta: map[string]any{basetypes.MetaValueFlowGaps: []string{basetypes.GapValueBindingBudget}}}))
			require.NoError(t, graph.AddNodeContext(t.Context(), &basetypes.Node{ID: "sink"}))
			request := QueryRequest{Starts: []string{"source"}, Targets: []string{"sink"}, Policy: Policy{Profile: basetypes.FlowTaint}}
			if reverse {
				request.Starts, request.Targets = request.Targets, request.Starts
				request.Direction = querypolicy.DirectionReverse
			}
			result, err := mustEngine(t, graph).QueryContext(t.Context(), request)
			require.NoError(t, err)
			require.Empty(t, result.Paths)
			var codes []string
			var compactGap *QueryGap
			for _, gap := range result.Gaps {
				codes = append(codes, gap.Code)
				if gap.Code == basetypes.GapValueBindingBudget {
					copy := gap
					compactGap = &copy
				}
			}
			require.Contains(t, codes, basetypes.GapValueBindingBudget)
			require.NotNil(t, compactGap)
			require.Nil(t, compactGap.Diagnostic, "compact-only metadata must not fabricate detailed provenance")
			require.NotEmpty(t, compactGap.BreakpointNodeID, "compact-only metadata must retain a useful gap anchor")
		})
	}
}

// TestOwnedDefinitionLoss keeps omitted definitions visible without inventing endpoint bindings.
func TestOwnedDefinitionLoss(t *testing.T) {
	for _, unknown := range []bool{false, true} {
		t.Run(map[bool]string{false: "owned", true: "unscoped"}[unknown], func(t *testing.T) {
			extracted := &basetypes.ExtractionResult{}
			for _, node := range []*basetypes.Node{
				{ID: "owner", Kind: basetypes.KindFunction, FilePath: "unit.go", StartLine: 2, EndLine: 4},
				{ID: "source", FilePath: "unit.go", StartLine: 3},
				{ID: "outside", FilePath: "unit.go", StartLine: 8},
				{ID: "sink", FilePath: "other.go", StartLine: 2},
			} {
				extracted.AddNode(node)
			}
			diagnostic := basetypes.StageDiagnostic{Code: basetypes.GapValueDefinitionMissing, Symbol: "owner", NodeID: "omitted-read", FilePath: "unit.go", Line: 3, Column: 7, Count: 1}
			if unknown {
				diagnostic.Symbol = "unknown"
			}
			extracted.Quality.Diagnostics = []basetypes.StageDiagnostic{diagnostic}
			basetypes.PersistValueFlowCompleteness(extracted)
			graph := graph_memory.New()
			for _, node := range extracted.Nodes {
				require.NoError(t, graph.AddNodeContext(t.Context(), node))
			}
			for _, source := range []string{"source", "outside"} {
				result, err := mustEngine(t, graph).QueryContext(t.Context(), QueryRequest{Starts: []string{source}, Targets: []string{"sink"}, Policy: Policy{Profile: basetypes.FlowTaint}})
				require.NoError(t, err)
				var losses []QueryGap
				for _, gap := range result.Gaps {
					if gap.Code == diagnostic.Code {
						losses = append(losses, gap)
					}
				}
				if source == "outside" && !unknown {
					require.Empty(t, losses)
					continue
				}
				require.Len(t, losses, 1)
				require.Equal(t, "omitted-read", losses[0].BreakpointNodeID)
				require.Equal(t, &diagnostic, losses[0].Diagnostic)
				require.Equal(t, analysiscontract.GapScopeRoot, losses[0].Scope)
				require.Equal(t, source, losses[0].From)
				require.Equal(t, []string{source}, losses[0].PrefixNodeIDs)
			}
		})
	}
}

// TestOperationDiagnosticUsesReachedRoot scopes a diagnostic attached to a
// reached state to that root branch, not to every query using the graph.
func TestOperationDiagnosticUsesReachedRoot(t *testing.T) {
	extracted := &basetypes.ExtractionResult{}
	for _, node := range []*basetypes.Node{
		{ID: "owner", Kind: basetypes.KindFunction, FilePath: "unit.go", StartLine: 2, EndLine: 4},
		{ID: "source", FilePath: "unit.go", StartLine: 3},
		{ID: "sink", FilePath: "other.go", StartLine: 2},
	} {
		extracted.AddNode(node)
	}
	diagnostic := basetypes.StageDiagnostic{Code: basetypes.GapOpaqueValueFlow, Symbol: "owner", NodeID: "operation", FilePath: "unit.go", Line: 3, Column: 7, Count: 1}
	extracted.Quality.Diagnostics = []basetypes.StageDiagnostic{diagnostic}
	basetypes.PersistValueFlowCompleteness(extracted)
	graph := graph_memory.New()
	for _, node := range extracted.Nodes {
		require.NoError(t, graph.AddNodeContext(t.Context(), node))
	}
	result, err := mustEngine(t, graph).QueryContext(t.Context(), QueryRequest{Starts: []string{"source"}, Targets: []string{"sink"}, Policy: Policy{Profile: basetypes.FlowTaint}})
	require.NoError(t, err)
	var operationGaps []QueryGap
	for _, gap := range result.Gaps {
		if gap.Code == basetypes.GapOpaqueValueFlow {
			operationGaps = append(operationGaps, gap)
		}
	}
	require.Len(t, operationGaps, 1)
	require.Equal(t, analysiscontract.GapScopeRoot, operationGaps[0].Scope)
	require.Equal(t, "source", operationGaps[0].From)
	require.Equal(t, []string{"source"}, operationGaps[0].PrefixNodeIDs)
}

// TestCorruptDefinitionDiagnostic rejects malformed provenance rather than returning a falsely complete result.
func TestCorruptDefinitionDiagnostic(t *testing.T) {
	graph := graph_memory.New()
	require.NoError(t, graph.AddNodeContext(t.Context(), &basetypes.Node{ID: "source", Meta: map[string]any{basetypes.MetaValueFlowDiagnostics: "corrupt"}}))
	_, err := mustEngine(t, graph).QueryContext(t.Context(), QueryRequest{Starts: []string{"source"}, Policy: Policy{Profile: basetypes.FlowTaint}})
	require.Error(t, err)
}
