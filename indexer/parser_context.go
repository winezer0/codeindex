package indexer

import (
	"path/filepath"

	"github.com/winezer0/codeindex/precontext/packageindex"
	"github.com/winezer0/codeindex/precontext/parserctx"
	"github.com/winezer0/parser/basetypes"
)

// buildParserContext 构造单文件 parser 只读上下文。
func (idx *Indexer) buildParserContext(absRoot, relPath, lang string) *basetypes.ParserContext {
	root := idx.effectiveAbsRoot(absRoot)
	idx.ensurePackageIndex(root)
	return parserctx.Build(parserctx.Input{
		AbsRoot:      root,
		RelPath:      relPath,
		Language:     lang,
		RepoPrefix:   idx.repoPrefix,
		WorkspaceID:  idx.workspaceID,
		ModuleSpecs:  idx.moduleSpecs,
		PackageIndex: idx.packageIndex,
		TSAliasCache: idx.tsalias,
	})
}

func (idx *Indexer) ensurePackageIndex(root string) {
	if idx.packageIndex != nil {
		return
	}
	idx.packageIndex = packageindex.NewPackageIndex()
	_ = idx.packageIndex.ScanRepo(root)
}

func (idx *Indexer) effectiveAbsRoot(absRoot string) string {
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
