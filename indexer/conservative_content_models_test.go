package indexer_test

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/parser/basetypes"
)

// assertNativeContentModels requires actual modeled output evidence rather than counting reachable paths alone.
func assertNativeContentModels(t *testing.T, nodes []*basetypes.Node, edges []*basetypes.Edge) {
	t.Helper()
	owners := map[string]string{}
	for _, node := range nodes {
		if basetypes.IsCallableNodeKind(node.Kind) {
			owners[node.Name] = node.ID
		}
	}
	for _, test := range []struct {
		owner, model string
		extent       string
	}{
		{"ReadContent", "go.io.receiver_to_buffer", basetypes.ContentExtentWrittenPrefix},
		{"FullReadContent", "go.io.reader_to_buffer", basetypes.ContentExtentWrittenPrefix},
		{"LeastReadContent", "go.io.reader_to_buffer", basetypes.ContentExtentWrittenPrefix},
		{"ScannerContent", "go.io.receiver_content_result", ""},
		{"ScannerBytesContent", "go.io.receiver_content_result", ""},
		{"DecodeContent", "go.encoding/json.Decode", basetypes.ContentExtentPartial},
	} {
		t.Run(test.owner, func(t *testing.T) {
			require.NotEmpty(t, owners[test.owner])
			var modeled []*basetypes.Edge
			for _, edge := range edges {
				if edge.Kind == basetypes.EdgeValueFlow && edge.Meta[basetypes.MetaCallerCallable] == owners[test.owner] && edge.Meta[basetypes.MetaContentModel] == test.model {
					modeled = append(modeled, edge)
				}
			}
			require.NotEmpty(t, modeled, "actual model content effect is required")
			if test.extent == "" {
				return
			}
			for _, edge := range modeled {
				require.Equal(t, test.extent, edge.Meta[basetypes.MetaContentExtent])
				require.Equal(t, basetypes.ValueAssumptionPartialContent, edge.Meta[basetypes.MetaValueAssumption])
				require.Equal(t, basetypes.ValueProofCandidate, edge.Meta[basetypes.MetaValueProof])
				if test.extent == basetypes.ContentExtentPartial {
					require.Nil(t, edge.Meta[basetypes.MetaContentLengthReturn])
					continue
				}
				require.NotNil(t, edge.Meta[basetypes.MetaContentLengthReturn])
				fact := basetypes.DataflowFactFromEdge(&basetypes.Edge{Meta: map[string]any{basetypes.MetaReturnPosition: edge.Meta[basetypes.MetaContentLengthReturn]}})
				require.True(t, fact.HasReturnIndex)
				require.Equal(t, 0, fact.ReturnIndex)
			}
		})
	}
}
