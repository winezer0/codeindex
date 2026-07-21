package indexer

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestContractSourceLanguage 验证 contract-only 扩展名识别不扩散到普通文件。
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
