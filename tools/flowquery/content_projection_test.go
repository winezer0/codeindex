package flowquery

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

// TestContentProjectionPreservesPartialEvidence keeps model identity and zero-based length through the public DTO.
func TestContentProjectionPreservesPartialEvidence(t *testing.T) {
	metadata := map[string]any{basetypes.MetaContentModel: "go.io.reader_to_buffer", basetypes.MetaContentModelVersion: 1,
		basetypes.MetaContentExtent: basetypes.ContentExtentWrittenPrefix, basetypes.MetaContentLengthReturn: 0,
		basetypes.MetaCandidate: true, basetypes.MetaValueProof: basetypes.ValueProofCandidate,
		basetypes.MetaValueAssumption: basetypes.ValueAssumptionPartialContent}
	projected := edgeInfo(&basetypes.Edge{From: "reader", To: "buffer", Kind: basetypes.EdgeValueFlow, Meta: metadata})
	require.Equal(t, metadata, projected.Meta)
	require.True(t, projected.Candidate)
	projected.Meta[basetypes.MetaContentModel] = "changed"
	require.Equal(t, "go.io.reader_to_buffer", metadata[basetypes.MetaContentModel])
	projected = edgeInfo(&basetypes.Edge{Meta: metadata})
	data, err := json.Marshal(projected)
	require.NoError(t, err)
	var restored toolscontract.EdgeInfo
	require.NoError(t, json.Unmarshal(data, &restored))
	require.Equal(t, float64(0), restored.Meta[basetypes.MetaContentLengthReturn])
	require.Equal(t, basetypes.ValueProofCandidate, restored.Meta[basetypes.MetaValueProof])
	require.Equal(t, metadata[basetypes.MetaContentModel], restored.Meta[basetypes.MetaContentModel])
}
