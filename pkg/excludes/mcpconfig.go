package excludes

import (
	"path"
	"path/filepath"
	"strings"
)

// agentConfigRoots 是编辑器/代理状态目录，Builtin 会整体排除（其批量内容——设置、对话记录、技能——是噪音），
// 但其中可能包含 MCP 服务配置，MCP-配置即图功能希望将此类配置纳入图中。
// 调用者进入这些子树时仅索引其中的 MCP 配置文件；参见索引器的 shouldExclude。
var agentConfigRoots = []string{".claude", ".kiro"}

// mcpConfigExactBasenames 和 mcpConfigSuffix 镜像了 MCP 配置提取器的 Extensions()（internal/parser/languages/mcp_config.go）——
// 请保持同步。".mcp.json" 作为后缀匹配（因此仓库根目录的 ".mcp.json" 或 "x.mcp.json" 都符合条件）；
// 其余为精确基名。
var mcpConfigExactBasenames = map[string]bool{
	"mcp.json":                   true,
	"claude_desktop_config.json": true,
}

const mcpConfigSuffix = ".mcp.json"

// InAgentConfigDir 报告一个仓库根目录相对路径是否位于某个代理配置目录（.claude/、.kiro/）的根下或内部。
// 用于在 Builtin 整体排除这些目录时，开辟一个"仅下钻但只索引 MCP 配置文件"的例外。
func InAgentConfigDir(relPath string) bool {
	rel := strings.TrimPrefix(filepath.ToSlash(relPath), "./")
	for _, root := range agentConfigRoots {
		if rel == root || strings.HasPrefix(rel, root+"/") {
			return true
		}
	}
	return false
}

// IsMCPConfigFile 报告路径的基名是否是被识别的 MCP 服务配置文件名称。
func IsMCPConfigFile(relPath string) bool {
	base := path.Base(filepath.ToSlash(relPath))
	if mcpConfigExactBasenames[base] {
		return true
	}
	return strings.HasSuffix(base, mcpConfigSuffix)
}
