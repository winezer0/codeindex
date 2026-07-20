package indexer

import (
	"github.com/winezer0/codeindex/precontext/parserctx"
	"github.com/winezer0/parser/basetypes"
)

// buildParserContext 构造单文件 parser 只读上下文。
func (idx *Indexer) buildParserContext(relPath, lang string) *basetypes.ParserContext {
	ctx := idx.prectx
	input := parserctx.Input{
		AbsRoot:      ctx.Repo.RootPath,
		RelPath:      relPath,
		Language:     lang,
		RepoPrefix:   ctx.Repo.RepoPrefix,
		WorkspaceID:  ctx.Repo.WorkspaceID,
		ModuleSpecs:  ctx.Manifests,
		PackageIndex: ctx.PackageIndex,
		ProjectIndex: ctx.ProjectIndex,
		TSAliasCache: ctx.TSAliasCache,
	}
	return parserctx.Build(input)
}
