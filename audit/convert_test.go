package audit

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/winezer0/codeindex/parser/basetypes"
)

// TestNodeToAudit_FieldsAligned 验证 AuditNode 12 字段从 basetypes.Node 正确映射。
func TestNodeToAudit_FieldsAligned(t *testing.T) {
	src := &basetypes.Node{
		ID:          "fn:pkg.Widget.Handle",
		Kind:        basetypes.KindMethod,
		Name:        "Handle",
		QualName:    "pkg.Widget.Handle",
		FilePath:    "pkg/widget.go",
		StartLine:   42,
		EndLine:     88,
		Language:    "go",
		RepoPrefix:  "github.com/x/y",
		WorkspaceID: "ws-1",
		ProjectID:   "proj-1",
		Meta:        map[string]any{"entry_point": true},
	}
	got := NodeToAudit(src)
	assert.Equal(t, src.ID, got.ID)
	assert.Equal(t, src.Kind, got.Kind)
	assert.Equal(t, src.Name, got.Name)
	assert.Equal(t, src.QualName, got.QualName)
	assert.Equal(t, src.FilePath, got.FilePath)
	assert.Equal(t, src.StartLine, got.StartLine)
	assert.Equal(t, src.EndLine, got.EndLine)
	assert.Equal(t, src.Language, got.Language)
	assert.Equal(t, src.RepoPrefix, got.RepoPrefix)
	assert.Equal(t, src.WorkspaceID, got.WorkspaceID)
	assert.Equal(t, src.ProjectID, got.ProjectID)
	assert.Equal(t, src.Meta, got.Meta)
}

// TestNodeToAudit_Nil 验证 nil 节点返回零值不 panic。
func TestNodeToAudit_Nil(t *testing.T) {
	assert.Equal(t, AuditNode{}, NodeToAudit(nil))
}

// TestNodeToAudit_ProxyFieldsDropped 验证代理节点字段（Origin/Stub/FetchedAt）
// 与 MCP 字段（AbsoluteFilePath）不进入审计视角。
func TestNodeToAudit_ProxyFieldsDropped(t *testing.T) {
	src := &basetypes.Node{
		ID:               "proxy:1",
		Origin:           "remote:svc-a",
		Stub:             true,
		AbsoluteFilePath: "/abs/path.go",
	}
	got := NodeToAudit(src)
	assert.Equal(t, "proxy:1", got.ID)
	assert.Empty(t, got.Meta)
}

// TestNodesToAudit_Batch 验证批量转换保留顺序与数量。
func TestNodesToAudit_Batch(t *testing.T) {
	src := []*basetypes.Node{{ID: "a"}, {ID: "b"}, {ID: "c"}}
	got := NodesToAudit(src)
	assert.Len(t, got, 3)
	assert.Equal(t, "a", got[0].ID)
	assert.Equal(t, "c", got[2].ID)
}

// TestNodesToAudit_Empty 验证空切片返回非 nil 空切片（避免 JSON null）。
func TestNodesToAudit_Empty(t *testing.T) {
	got := NodesToAudit(nil)
	assert.NotNil(t, got)
	assert.Empty(t, got)
}

// TestEdgeToAudit_AccuracyTransmitted 验证准确度字段（Tier/Origin/ConfidenceLabel）
// 一并透传——这是准确度优先策略的载体，不得丢失。
func TestEdgeToAudit_AccuracyTransmitted(t *testing.T) {
	src := &basetypes.Edge{
		From:            "caller",
		To:              "callee",
		Kind:            basetypes.EdgeCalls,
		FilePath:        "a.go",
		Line:            10,
		Origin:          "ast_inferred",
		Tier:            "heuristic",
		ConfidenceLabel: "名称推断",
		CrossRepo:       true,
		Context:         "parameter_type",
		ReturnUsage:     "discarded",
		Via:             "swift-bridge",
		Alias:           "renamed",
		Meta:            map[string]any{"k": "v"},
	}
	got := EdgeToAudit(src)
	assert.Equal(t, src.From, got.From)
	assert.Equal(t, src.To, got.To)
	assert.Equal(t, src.Kind, got.Kind)
	assert.Equal(t, src.FilePath, got.FilePath)
	assert.Equal(t, src.Line, got.Line)
	assert.Equal(t, "ast_inferred", got.Origin, "Origin 必须透传以承载准确度策略")
	assert.Equal(t, "heuristic", got.Tier, "Tier 必须透传以承载准确度策略")
	assert.Equal(t, "名称推断", got.ConfidenceLabel, "ConfidenceLabel 必须透传")
	assert.Equal(t, src.CrossRepo, got.CrossRepo)
	assert.Equal(t, src.Context, got.Context)
	assert.Equal(t, src.ReturnUsage, got.ReturnUsage)
	assert.Equal(t, src.Via, got.Via)
	assert.Equal(t, src.Alias, got.Alias)
	assert.Equal(t, src.Meta, got.Meta)
}

// TestEdgeToAudit_Nil 验证 nil 边返回零值不 panic。
func TestEdgeToAudit_Nil(t *testing.T) {
	assert.Equal(t, AuditEdge{}, EdgeToAudit(nil))
}

// TestEdgesToAudit_Batch 验证批量转换。
func TestEdgesToAudit_Batch(t *testing.T) {
	src := []*basetypes.Edge{{From: "a", To: "b"}, {From: "c", To: "d"}}
	got := EdgesToAudit(src)
	assert.Len(t, got, 2)
	assert.Equal(t, "a", got[0].From)
	assert.Equal(t, "d", got[1].To)
}

// TestEdgesToAudit_Empty 验证空切片返回非 nil。
func TestEdgesToAudit_Empty(t *testing.T) {
	got := EdgesToAudit(nil)
	assert.NotNil(t, got)
	assert.Empty(t, got)
}

// TestAuditNodeToBase_RoundTrip 验证正向→反向的字段往返一致性
// （代理/MCP 字段本就不在 AuditNode，往返后应为空）。
func TestAuditNodeToBase_RoundTrip(t *testing.T) {
	orig := AuditNode{
		ID:        "n1",
		Kind:      basetypes.KindFunction,
		Name:      "foo",
		QualName:  "pkg.foo",
		FilePath:  "f.go",
		StartLine: 1,
		EndLine:   2,
		Language:  "go",
		Meta:      map[string]any{"x": 1},
	}
	back := AuditNodeToBase(orig)
	assert.Equal(t, orig.ID, back.ID)
	assert.Equal(t, orig.Kind, back.Kind)
	assert.Equal(t, orig.Name, back.Name)
	assert.Equal(t, orig.QualName, back.QualName)
	assert.Equal(t, orig.FilePath, back.FilePath)
	assert.Equal(t, orig.StartLine, back.StartLine)
	assert.Equal(t, orig.EndLine, back.EndLine)
	assert.Equal(t, orig.Language, back.Language)
	assert.Equal(t, orig.Meta, back.Meta)
	assert.Empty(t, back.Origin, "代理字段往返后应为空")
	assert.Empty(t, back.AbsoluteFilePath, "MCP 字段往返后应为空")
}

// TestAuditEdgeToBase_RoundTrip 验证正向→反向的字段往返一致性，
// 且 Confidence（审计视角不可见）不回填。
func TestAuditEdgeToBase_RoundTrip(t *testing.T) {
	orig := AuditEdge{
		From:            "x",
		To:              "y",
		Kind:            basetypes.EdgeCalls,
		FilePath:        "f.go",
		Line:            5,
		Origin:          "lsp_resolved",
		Tier:            "lsp",
		ConfidenceLabel: "high",
		CrossRepo:       true,
		Context:         "call",
		ReturnUsage:     "returned",
		Via:             "v",
		Alias:           "a",
		Meta:            map[string]any{"k": "v"},
	}
	back := AuditEdgeToBase(orig)
	assert.Equal(t, orig.From, back.From)
	assert.Equal(t, orig.To, back.To)
	assert.Equal(t, orig.Kind, back.Kind)
	assert.Equal(t, orig.FilePath, back.FilePath)
	assert.Equal(t, orig.Line, back.Line)
	assert.Equal(t, orig.Origin, back.Origin)
	assert.Equal(t, orig.Tier, back.Tier)
	assert.Equal(t, orig.ConfidenceLabel, back.ConfidenceLabel)
	assert.Equal(t, orig.CrossRepo, back.CrossRepo)
	assert.Equal(t, orig.Context, back.Context)
	assert.Equal(t, orig.ReturnUsage, back.ReturnUsage)
	assert.Equal(t, orig.Via, back.Via)
	assert.Equal(t, orig.Alias, back.Alias)
	assert.Equal(t, orig.Meta, back.Meta)
	assert.Equal(t, 0.0, back.Confidence, "Confidence 审计视角不可见，不回填")
}
