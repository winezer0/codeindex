package model

import (
	"strings"

	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/memstore"
)

// Extractor 定义契约提取器接口。
// 入参为文件路径、源码和文件内存储；返回值为提取出的契约列表。
type Extractor interface {
	Extract(filePath string, src []byte, store memstore.Store) []Contract
	SupportedLanguages() []string
}

// FilterNodesByFile 按文件路径过滤节点列表。
// 入参为文件路径和节点列表；返回值为属于该文件的节点列表。
func FilterNodesByFile(filePath string, nodes []*basetypes.Node) []*basetypes.Node {
	var result []*basetypes.Node
	for _, n := range nodes {
		if n != nil && n.FilePath == filePath {
			result = append(result, n)
		}
	}
	return result
}

// FindEnclosingSymbol 查找包含指定行号的最近符号节点。
// 入参为节点列表和行号；返回值为符号节点 ID，未找到时返回空字符串。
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
// 入参为按行切分的源码和字节偏移；返回值为对应行号。
func LineAtOffset(lines []string, offset int) int {
	pos := 0
	for i, l := range lines {
		pos = pos + len(l) + 1
		if pos > offset {
			return i + 1
		}
	}
	return len(lines)
}

// ContainsString 判断字符串切片是否包含指定元素。
// 入参为字符串切片和目标字符串；返回值表示是否包含。
func ContainsString(slice []string, s string) bool {
	for _, v := range slice {
		if v == s {
			return true
		}
	}
	return false
}

// NormalizeHTTPPath 规范化 HTTP 路径。
// 入参为原始路径；返回值为带前导斜杠且去除末尾斜杠的路径。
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

// NormalizeHTTPPathWithParams 规范化 HTTP 路径并返回参数名。
// 入参为原始路径；返回值为规范化路径和参数名列表。
func NormalizeHTTPPathWithParams(path string) (string, []string) {
	return basetypes.NormalizeRoutePath(path)
}

// ApplyParserContextToContract 将 parser 上下文补充到契约字段与元数据。
// 入参为待补充的契约和只读 parser 上下文；返回值为空，只填充空字段与缺失元数据。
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
