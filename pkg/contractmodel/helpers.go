package model

import (
	"strings"

	"github.com/winezer0/parser/basetypes"
)

// FindEnclosingSymbol 查找包含指定行号的最近符号节点。
func FindEnclosingSymbol(nodes []*basetypes.Node, line int) string {
	var best *basetypes.Node
	for _, n := range nodes {
		if n != nil && n.StartLine <= line && n.EndLine >= line {
			if best == nil || (n.EndLine-n.StartLine) < (best.EndLine-best.StartLine) {
				best = n
			}
		}
	}
	if best == nil {
		return ""
	}
	if best.QualName != "" {
		return best.QualName
	}
	return best.ID
}

// LineAtOffset 根据字节偏移计算 1-based 行号。
func LineAtOffset(lines []string, offset int) int {
	pos := 0
	for i, line := range lines {
		pos += len(line) + 1
		if pos > offset {
			return i + 1
		}
	}
	return len(lines)
}

// NormalizeHTTPPath 规范化 HTTP 路径。
func NormalizeHTTPPath(path string) string {
	path = strings.TrimSpace(path)
	if path == "" {
		return "/"
	}
	if strings.HasPrefix(path, "http://") || strings.HasPrefix(path, "https://") {
		return path
	}
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	if len(path) > 1 && strings.HasSuffix(path, "/") {
		path = strings.TrimSuffix(path, "/")
	}
	return path
}

// ApplyParserContextToContract 将 parser 上下文补充到契约字段与元数据。
func ApplyParserContextToContract(c *Contract, pc *basetypes.ParserContext) {
	if c == nil || pc == nil {
		return
	}
	if pc.Workspace != nil {
		applyWorkspaceContextToContract(c, pc.Workspace)
	}
	if pc.Module != nil {
		applyModuleContextToContract(c, pc.Module)
	}
}

func applyWorkspaceContextToContract(c *Contract, wc *basetypes.WorkspaceContext) {
	if wc == nil {
		return
	}
	if c.RepoPrefix == "" {
		c.RepoPrefix = wc.RepoPrefix
	}
	if c.WorkspaceID == "" {
		c.WorkspaceID = wc.WorkspaceID
	}
	if c.ProjectID == "" {
		c.ProjectID = wc.ProjectID
	}
	setContractMeta(&c.Meta, basetypes.MetaRepoPrefix, wc.RepoPrefix)
	setContractMeta(&c.Meta, basetypes.MetaWorkspaceID, wc.WorkspaceID)
	setContractMeta(&c.Meta, basetypes.MetaProjectID, wc.ProjectID)
	setContractMeta(&c.Meta, basetypes.MetaWorkspaceRoot, wc.Root)
}

func applyModuleContextToContract(c *Contract, mc *basetypes.ModuleContext) {
	if mc == nil {
		return
	}
	if c.PkgName == "" {
		c.PkgName = mc.ModuleName
	}
	setContractMeta(&c.Meta, basetypes.MetaModuleName, mc.ModuleName)
	setContractMeta(&c.Meta, basetypes.MetaModuleRoot, mc.Root)
	setContractMeta(&c.Meta, basetypes.MetaModuleLanguage, mc.Language)
}

func setContractMeta(meta *map[string]any, key, value string) {
	if key == "" || value == "" {
		return
	}
	if *meta == nil {
		*meta = make(map[string]any)
	}
	if _, exists := (*meta)[key]; !exists {
		(*meta)[key] = value
	}
}
