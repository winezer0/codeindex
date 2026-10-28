package graph_store

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/parser/basetypes"
)

// TestConstantNormalization verifies the shared authority independently of storage adapters.
func TestConstantNormalization(t *testing.T) {
	node := &basetypes.Node{ID: "constant", Kind: basetypes.KindConstant, ScopeID: "scope", WorkspaceID: "workspace", RepoPrefix: "repo", FilePath: "main.go"}
	row := ConstantValueRow{NodeID: node.ID, FilePath: "./main.go", Value: "value"}
	for _, tc := range []struct {
		name, scopeID string
		row           ConstantValueRow
		kind          basetypes.NodeKind
		wantErr       bool
	}{
		{"constant", "scope", row, basetypes.KindConstant, false},
		{"enum member", "scope", row, basetypes.KindEnumMember, false},
		{"wrong kind", "scope", row, basetypes.KindFunction, true},
		{"empty scope", "", row, basetypes.KindConstant, true},
		{"wrong scope", "other", row, basetypes.KindConstant, true},
		{"missing node", "scope", ConstantValueRow{NodeID: "missing", FilePath: "main.go"}, basetypes.KindConstant, true},
		{"escaping path", "scope", ConstantValueRow{NodeID: node.ID, FilePath: "../main.go"}, basetypes.KindConstant, true},
		{"wrong workspace", "scope", ConstantValueRow{NodeID: node.ID, FilePath: "main.go", WorkspaceID: "other"}, basetypes.KindConstant, true},
		{"wrong repo", "scope", ConstantValueRow{NodeID: node.ID, FilePath: "main.go", RepoPrefix: "other"}, basetypes.KindConstant, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			copy := *node
			copy.Kind = tc.kind
			got, err := NormalizeConstantValues(tc.scopeID, []ConstantValueRow{tc.row, tc.row}, map[string]*basetypes.Node{node.ID: &copy})
			if tc.wantErr {
				require.Error(t, err)
				require.Nil(t, got)
				return
			}
			require.NoError(t, err)
			require.Equal(t, []ConstantValueRow{{ScopeID: "scope", NodeID: node.ID, FilePath: "main.go", Value: "value", WorkspaceID: "workspace", RepoPrefix: "repo"}}, got)
		})
	}
	require.Equal(t, "./main.go", row.FilePath)
}
