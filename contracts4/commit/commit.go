// Package commit writes extracted contracts into graph-shaped results.
package commit

import (
	"github.com/winezer0/codeindex/contracts4/model"
	"github.com/winezer0/parser/basetypes"
)

// Append 将 Contract 转换为 KindContract 节点和本文件 provides/consumes 边。
// 入参 result 为当前文件解析结果，contracts 为提取到的契约；无返回值，直接追加到 result。
func Append(result *basetypes.ExtractionResult, contracts []model.Contract) {
	if result == nil {
		return
	}
	for i := range contracts {
		appendOne(result, contracts[i])
	}
}

func appendOne(result *basetypes.ExtractionResult, c model.Contract) {
	if c.ID == "" {
		return
	}
	node := contractNode(c)
	result.AddNode(node)
	if c.SymbolID == "" {
		return
	}
	result.AddEdge(contractEdge(c))
}

func contractNode(c model.Contract) *basetypes.Node {
	meta := map[string]any{
		basetypes.MetaType:         string(c.Type),
		basetypes.MetaRole:         string(c.Role),
		basetypes.MetaSymbolID:     c.SymbolID,
		basetypes.MetaLine:         c.Line,
		basetypes.MetaConfidence:   c.Confidence,
		basetypes.MetaContractID:   c.ID,
		basetypes.MetaContractMeta: c.Meta,
	}
	return &basetypes.Node{
		ID:        c.ID,
		Kind:      basetypes.KindContract,
		Name:      c.ID,
		FilePath:  c.FilePath,
		StartLine: c.Line,
		Language:  "contract",
		Meta:      meta,
	}
}

func contractEdge(c model.Contract) *basetypes.Edge {
	kind := basetypes.EdgeConsumes
	if c.Role == model.RoleProvider {
		kind = basetypes.EdgeProvides
	}
	return &basetypes.Edge{
		From:       c.SymbolID,
		To:         c.ID,
		Kind:       kind,
		SourceFile: c.FilePath,
		Line:       c.Line,
		Confidence: c.Confidence,
		Origin:     basetypes.OriginASTInferred,
		Meta: map[string]any{
			basetypes.MetaContractID: c.ID,
		},
	}
}
