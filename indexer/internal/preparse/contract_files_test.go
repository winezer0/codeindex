package preparse

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestContractSourceLanguage verifies that contract-only extension recognition does not spread to ordinary files.
func TestContractSourceLanguage(t *testing.T) {
	tests := []struct {
		path string
		want string
		ok   bool
	}{
		{path: "api.proto", want: contractLanguageProto, ok: true},
		{path: "schema.graphql", want: contractLanguageGraphQL, ok: true},
		{path: "schema.GQL", want: contractLanguageGraphQL, ok: true},
		{path: "README.md", ok: false},
	}
	for _, tc := range tests {
		t.Run(tc.path, func(t *testing.T) {
			got, ok := contractSourceLanguage(tc.path)
			assert.Equal(t, tc.ok, ok)
			assert.Equal(t, tc.want, got)
		})
	}
}
