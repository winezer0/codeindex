package zeroedge

import (
	"context"
	"strings"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/parser/basetypes"
)

// TestCaveatForZeroEdge_NotFoundMessage 断言查询的 id 不在图中（例如拼写错误或缺少仓库前缀）
// 时获得指向 id 的警告——同时仍然携带不可信类以便触发安全门——并且现有的零边符号保留 extraction-gap 消息。
func TestCaveatForZeroEdge_NotFoundMessage(t *testing.T) {
	g := graph_memory.New()
	g.AddNodeContext(context.Background(), &basetypes.Node{ID: "repo/a.go::Lonely", Kind: basetypes.KindFunction, Name: "Lonely"}) // exists, no edges

	notFound := mustCaveatForZeroEdge(t, g, "a.go::Missing")
	if notFound == nil || notFound.Class != ZeroEdgePossibleExtractionGap {
		t.Fatalf("a not-found id must still carry the untrustworthy class; got %+v", notFound)
	}
	if !strings.Contains(notFound.Message, "repo prefix") {
		t.Errorf("not-found message should point at the id/prefix; got %q", notFound.Message)
	}

	existing := mustCaveatForZeroEdge(t, g, "repo/a.go::Lonely")
	if existing == nil {
		t.Fatal("an existing zero-edge symbol should still carry a caveat")
	}
	if strings.Contains(existing.Message, "repo prefix") {
		t.Errorf("an existing zero-edge symbol should get the extraction-gap message, not the not-found one; got %q", existing.Message)
	}
}
