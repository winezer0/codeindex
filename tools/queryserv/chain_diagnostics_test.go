package queryserv

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/codeindex/graph/graphquery/chainfuncsflow"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

// TestChainDiagnosticsPreserveUnknownFacts distinguishes missing nodes from absent ownership.
func TestChainDiagnosticsPreserveUnknownFacts(t *testing.T) {
	a, b := chainDefinition("A", 1, 10), chainDefinition("B", 12, 30)
	for _, test := range []struct {
		name      string
		missing   bool
		column    int
		truncated bool
		want      chainfuncsflow.ProjectionFailure
	}{
		{"success", false, 3, false, ""},
		{"missing-node", true, 3, false, chainfuncsflow.FailureNodeMissing},
		{"missing-occurrence", false, 0, false, chainfuncsflow.FailureEdgeEvidence},
		{"truncated", false, 3, true, chainfuncsflow.FailureTruncated},
	} {
		t.Run(test.name, func(t *testing.T) {
			service := chainService(t, a, b)
			target := b.ID
			if test.missing {
				target = "missing-definition"
			}
			path := toolscontract.GraphPath{NodeIDs: []string{a.ID, target}, Truncated: test.truncated, Edges: []toolscontract.EdgeInfo{{From: a.ID, To: target, Kind: basetypes.EdgeCalls, SourceFile: "main.go", Line: 5, SourceCol: test.column}}}
			result, err := service.QueryChainFacts(t.Context(), toolscontract.ChainFactsRequest{Path: path})
			require.NoError(t, err)
			require.Equal(t, test.want, result.ProjectionFailure)
			if test.missing {
				require.Equal(t, []string{target}, result.MissingNodeIDs)
			} else {
				require.Empty(t, result.MissingNodeIDs)
			}
			data, err := json.Marshal(result)
			require.NoError(t, err)
			var reopened toolscontract.ChainFactsResult
			require.NoError(t, json.Unmarshal(data, &reopened))
			require.Equal(t, result, reopened)
		})
	}
}

// TestFileRootProjectionReportsAbsentOwner keeps package-level evidence independent of functions.
func TestFileRootProjectionReportsAbsentOwner(t *testing.T) {
	file := chainDefinition("main.go", 1, 30)
	file.Kind = basetypes.KindFile
	file.InitNodeID()
	api := chainDefinition("Join", 0, 0)
	api.FilePath, api.StartCol, api.EndCol = "", 0, 0
	api.InitNodeID()
	path := toolscontract.GraphPath{NodeIDs: []string{file.ID, api.ID}, Edges: []toolscontract.EdgeInfo{{From: file.ID, To: api.ID, Kind: basetypes.EdgeCalls, SourceFile: "main.go", Line: 5, SourceCol: 4}}}
	service := chainService(t, file, api)
	result, err := service.QueryChainFacts(t.Context(), toolscontract.ChainFactsRequest{Path: path})
	require.NoError(t, err)
	require.Equal(t, chainfuncsflow.FailureOwnerMissing, result.ProjectionFailure)
	require.Empty(t, result.MissingNodeIDs)
	require.Equal(t, file.ID, result.Chain.Nodes[0].ID)
	require.Empty(t, result.Chain.Nodes[0].Owner.ID)
	_, valid := chainfuncsflow.Project(result.Chain)
	require.False(t, valid)
	_, err = service.QueryChainFacts(t.Context(), toolscontract.ChainFactsRequest{Path: path, ExpectedSnapshotIdentity: "unrelated-snapshot"})
	require.ErrorIs(t, err, toolscontract.ErrRevisionMismatch)
}
