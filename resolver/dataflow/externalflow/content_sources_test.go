package externalflow

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/parser/basetypes"
)

// TestPartialOutputEvidence retains incomplete intervals through serialization without mutating prior facts.
func TestPartialOutputEvidence(t *testing.T) {
	length := 0
	original := map[string]any{basetypes.MetaValueAssumption: basetypes.ValueAssumptionOpaqueOutput, basetypes.MetaCandidate: true}
	model := &basetypes.ContentModel{ID: "test.reader", Version: 1}
	effect := basetypes.ContentEffect{Extent: basetypes.ContentExtentWrittenPrefix, LengthReturn: &length}
	metadata := outputMetadata(original, model, effect)
	require.Equal(t, basetypes.ValueAssumptionOpaqueOutput, original[basetypes.MetaValueAssumption])
	require.Equal(t, basetypes.ValueAssumptionPartialContent, metadata[basetypes.MetaValueAssumption])
	require.Equal(t, true, metadata[basetypes.MetaCandidate])
	require.Equal(t, basetypes.ValueProofCandidate, metadata[basetypes.MetaValueProof])
	encoded, err := json.Marshal(metadata)
	require.NoError(t, err)
	var restored map[string]any
	require.NoError(t, json.Unmarshal(encoded, &restored))
	require.Equal(t, float64(0), restored[basetypes.MetaContentLengthReturn])
	require.Equal(t, model.ID, restored[basetypes.MetaContentModel])
	require.Equal(t, basetypes.ContentExtentWrittenPrefix, restored[basetypes.MetaContentExtent])
}

// TestMissingReceiverKeepsFallback rejects a model whose actual receiver dependency was not extracted.
func TestMissingReceiverKeepsFallback(t *testing.T) {
	model := &basetypes.ContentModel{Effects: []basetypes.ContentEffect{{From: basetypes.ContentPort{Kind: basetypes.ContentPortReceiver}}}}
	invocation := Invocation{Call: &basetypes.Edge{}}
	require.False(t, modelInputsAvailable(invocation, model))
	model.Effects[0].From.Kind = basetypes.ContentPortArgument
	require.True(t, modelInputsAvailable(invocation, model))
	model.Effects[0].From.Field = "unsupported"
	model.Effects[0].To = basetypes.ContentPort{Kind: basetypes.ContentPortArgument, Field: basetypes.ContentStorageField}
	require.False(t, supportedModel(model))
}
