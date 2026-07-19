package indexer3

import (
	"os"
	"path/filepath"

	"github.com/winezer0/codeindex/pkg/projectdetect"
	"github.com/winezer0/parser/basetypes"
)

// buildParserContext 构造单文件 parser 只读上下文。
func (idx *Indexer3) buildParserContext(absRoot, relPath, lang string) *basetypes.ParserContext {
	root := idx.effectiveAbsRoot(absRoot)
	fullPath := filepath.Join(root, relPath)
	projectID := projectdetect.DetectProjectID(fullPath)
	projectRoot := detectProjectRoot(fullPath)
	return &basetypes.ParserContext{
		Workspace: &basetypes.WorkspaceContext{
			Root:        root,
			RepoPrefix:  idx.repoPrefix,
			WorkspaceID: idx.workspaceID,
			ProjectID:   projectID,
		},
		Module: &basetypes.ModuleContext{
			Root:       projectRoot,
			Language:   lang,
			ModuleName: projectID,
		},
	}
}

func (idx *Indexer3) effectiveAbsRoot(absRoot string) string {
	if absRoot == "" {
		absRoot = idx.rootPath
	}
	if absRoot == "" {
		absRoot = "."
	}
	if root, err := filepath.Abs(absRoot); err == nil {
		return root
	}
	return absRoot
}

func detectProjectRoot(filePath string) string {
	dir := filepath.Dir(filePath)
	for {
		if hasProjectMarker(dir) {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return ""
		}
		dir = parent
	}
}

func hasProjectMarker(dir string) bool {
	for _, marker := range projectdetect.ProjectMarkers {
		info, err := os.Stat(filepath.Join(dir, marker))
		if err == nil && !info.IsDir() {
			return true
		}
	}
	return false
}
