package testdata_indexer_test

import (
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/parser/basetypes"
)

// TestDiffEdges_UpgradedStubToExternalIsUpdated 验证 DiffEdges 能正确识别
// 未解析边（UNRS 格式）→ 已解析边的升级。
func TestDiffEdges_UpgradedStubToExternalIsUpdated(t *testing.T) {
	before := []*basetypes.Edge{
		basetypes.MakeEdge(
			"main.go::main",
			basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: "net/http::HandleFunc", IsResolved: false},
			basetypes.EdgeCalls,
			"main.go",
			8,
		),
	}
	after := []*basetypes.Edge{
		basetypes.MakeEdge(
			"main.go::main",
			basetypes.ToNode{
				IsResolved: true,
				NodeKind:   basetypes.KindFunction,
				Name:       "HandleFunc",
				FilePath:   "net/http",
				StartLine:  1,
				StartCol:   1,
			},
			basetypes.EdgeCalls,
			"main.go",
			8,
		),
	}

	diff := DiffEdges(before, after)
	require.Len(t, diff.Updated, 1, "should detect the unresolved→resolved upgrade")
	require.Empty(t, diff.Added, "no net-new edges expected")
	require.Empty(t, diff.Removed, "no orphan edges expected")

	// 验证 Before 为 UNRS 格式，After 为 resolved 格式
	require.True(t, basetypes.IsUnresolvedTarget(diff.Updated[0].Before.To),
		"before.To should be UNRS format, got: %s", diff.Updated[0].Before.To)
	require.False(t, basetypes.IsUnresolvedTarget(diff.Updated[0].After.To),
		"after.To should be resolved, got: %s", diff.Updated[0].After.To)
}
