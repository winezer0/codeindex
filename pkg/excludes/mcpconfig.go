package excludes

import (
	"path"
	"path/filepath"
	"strings"
)

// agentConfigRoots are editor/agent state directories that Builtin excludes wholesale
// (their bulk content — settings, conversation history, skills — is noise), but which may
// contain MCP service configurations that the MCP-config-as-graph feature wants in the
// graph. Callers descending into these subtrees index only the MCP config files within;
// see the indexer's shouldExclude.
var agentConfigRoots = []string{".claude", ".kiro"}

// mcpConfigExactBasenames and mcpConfigSuffix mirror the MCP config extractor's
// Extensions() (internal/parser/languages/mcp_config.go) — keep in sync. ".mcp.json"
// matches as a suffix (so both a repo-root ".mcp.json" and "x.mcp.json" qualify);
// the rest are exact base names.
var mcpConfigExactBasenames = map[string]bool{
	"mcp.json":                   true,
	"claude_desktop_config.json": true,
}

const mcpConfigSuffix = ".mcp.json"

// InAgentConfigDir reports whether a repository-root-relative path lies at or inside an
// agent config directory (.claude/, .kiro/). Used to carve out a "descend but only index
// MCP config files" exception when Builtin otherwise excludes these directories wholesale.
func InAgentConfigDir(relPath string) bool {
	rel := strings.TrimPrefix(filepath.ToSlash(relPath), "./")
	for _, root := range agentConfigRoots {
		if rel == root || strings.HasPrefix(rel, root+"/") {
			return true
		}
	}
	return false
}

// IsMCPConfigFile reports whether the base name of a path is a recognized MCP service
// config file name.
func IsMCPConfigFile(relPath string) bool {
	base := path.Base(filepath.ToSlash(relPath))
	if mcpConfigExactBasenames[base] {
		return true
	}
	return strings.HasSuffix(base, mcpConfigSuffix)
}
