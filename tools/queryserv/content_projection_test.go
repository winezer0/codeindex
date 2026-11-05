package queryserv

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/parser/basetypes"
)

// TestContentQueryProjectionRetainsEvidence protects non-flow query consumers as well as the flow DTO.
func TestContentQueryProjectionRetainsEvidence(t *testing.T) {
	metadata := map[string]any{basetypes.MetaContentModel: "go.encoding/json.Decode", basetypes.MetaContentModelVersion: 2,
		basetypes.MetaContentExtent: basetypes.ContentExtentPartial, basetypes.MetaCandidate: true}
	projected := edgeInfo(&basetypes.Edge{From: "decoder", To: "value", Kind: basetypes.EdgeValueFlow, Meta: metadata})
	require.Equal(t, metadata, projected.Meta)
	require.True(t, projected.Candidate)
	projected.Meta[basetypes.MetaContentExtent] = "changed"
	require.Equal(t, basetypes.ContentExtentPartial, metadata[basetypes.MetaContentExtent])
}
