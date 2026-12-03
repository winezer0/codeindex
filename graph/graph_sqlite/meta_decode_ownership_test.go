package graph_sqlite

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/parser/basetypes"
)

// TestDecodeMetaPrivateOwnership preserves independent row results and exact nested types.
func TestDecodeMetaPrivateOwnership(t *testing.T) {
	input := []byte(`{"signature":"f()","candidate_count":0,"custom":{"large":9007199254740993,"items":[1,2.5]},"methods":["A","B"],"contract_meta":{"line":7},"candidate_evidence":[{"candidate_id":"a"}]}`)
	first, err := decodeMeta(input)
	require.NoError(t, err)
	second, err := decodeMeta(input)
	require.NoError(t, err)
	require.Equal(t, first, second)
	require.Equal(t, int(9007199254740993), second["custom"].(map[string]any)["large"])
	require.Equal(t, []any{1, 2.5}, second["custom"].(map[string]any)["items"])
	first[basetypes.MetaSignature] = "changed"
	first["custom"].(map[string]any)["items"].([]any)[0] = 9
	first[basetypes.MetaMethods].([]string)[0] = "changed"
	first[basetypes.MetaContractMeta].(map[string]any)["line"] = 9
	first[basetypes.MetaCandidateEvidence].([]basetypes.CandidateEvidence)[0].CandidateID = "changed"
	require.Equal(t, "f()", second[basetypes.MetaSignature])
	require.Equal(t, 0, second[basetypes.MetaCandidateCount])
	require.Equal(t, []any{1, 2.5}, second["custom"].(map[string]any)["items"])
	require.Equal(t, []string{"A", "B"}, second[basetypes.MetaMethods])
	require.Equal(t, map[string]any{"line": 7}, second[basetypes.MetaContractMeta])
	require.Equal(t, "a", second[basetypes.MetaCandidateEvidence].([]basetypes.CandidateEvidence)[0].CandidateID)
}

// TestDecodeMetaPrivateMapFieldSemantics preserves absent, null, duplicate and case-sensitive tail keys.
func TestDecodeMetaPrivateMapFieldSemantics(t *testing.T) {
	for _, test := range []struct {
		input string
		want  map[string]any
	}{
		{`{}`, nil},
		{`{"signature":null,"candidate_count":null}`, nil},
		{`{"signature":"","candidate_count":0}`, map[string]any{"signature": "", "candidate_count": 0}},
		{`{"complexity":1,"Complexity":3,"COMPLEXITY":5,"custom":null}`, map[string]any{"complexity": 5, "Complexity": 3, "COMPLEXITY": 5, "custom": nil}},
	} {
		t.Run(test.input, func(t *testing.T) {
			got, err := decodeMeta([]byte(test.input))
			require.NoError(t, err)
			require.Equal(t, test.want, got)
		})
	}
}
