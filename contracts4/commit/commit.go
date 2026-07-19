// Package commit writes extracted contracts into graph-shaped results.
package commit

import (
	"github.com/winezer0/codeindex/contracts4/model"
	"github.com/winezer0/parser/basetypes"
)

// Append 灏?Contract 杞崲涓?KindContract 鑺傜偣鍜屾湰鏂囦欢 provides/consumes 杈广€?// 鍏ュ弬 result 涓哄綋鍓嶆枃浠惰В鏋愮粨鏋滐紝contracts 涓烘彁鍙栧埌鐨勫绾︼紱鏃犺繑鍥炲€硷紝鐩存帴杩藉姞鍒?result銆?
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
		ID:          c.ID,
		Kind:        basetypes.KindContract,
		Name:        c.ID,
		FilePath:    c.FilePath,
		StartLine:   c.Line,
		Language:    "contract",
		RepoPrefix:  c.RepoPrefix,
		WorkspaceID: c.WorkspaceID,
		ProjectID:   c.ProjectID,
		PkgName:     c.PkgName,
		Meta:        meta,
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
