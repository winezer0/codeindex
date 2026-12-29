package indexer

import (
	"fmt"
	"strings"

	"github.com/winezer0/codeindex/precontext"
	"github.com/winezer0/codeindex/precontext/parserctx"
	"github.com/winezer0/parser/basetypes"
)

// validateParserPrecontext verifies the identity required by production parsing.
// The root project fallback ensures every indexed file has a project scope.
func validateParserPrecontext(ctx *precontext.Context) error {
	if ctx == nil {
		return fmt.Errorf("parser precontext is nil")
	}
	if strings.TrimSpace(ctx.Repo.RootPath) == "" {
		return fmt.Errorf("parser precontext repository root is empty")
	}
	if strings.TrimSpace(ctx.Repo.RepoPrefix) == "" {
		return fmt.Errorf("parser precontext repo prefix is empty")
	}
	if strings.TrimSpace(ctx.Repo.WorkspaceID) == "" {
		return fmt.Errorf("parser precontext workspace ID is empty")
	}
	return nil
}

// buildParserContext constructs a read-only context for the single-file parser.
// The project scope is always populated; the root project uses ".".
func (idx *Indexer) buildParserContext(relPath, lang string) (*basetypes.ParserContext, error) {
	ctx := idx.prectx
	input := parserctx.Input{
		AbsRoot:            ctx.Repo.RootPath,
		RelPath:            relPath,
		Language:           lang,
		RepoPrefix:         ctx.Repo.RepoPrefix,
		WorkspaceID:        ctx.Repo.WorkspaceID,
		ModuleSpecs:        ctx.Manifests,
		PackageIndex:       ctx.PackageIndex,
		ProjectIndex:       ctx.ProjectIndex,
		ModuleIndex:        ctx.ModuleIndex,
		TSAliasCache:       ctx.TSAliasCache,
		ImportNames:        idx.importNames.Names(lang),
		RuntimeEnvironment: idx.config.RuntimeEnvironment,
		SystemEnvironment:  idx.config.SystemEnvironments[lang],
	}
	return parserctx.Build(input)
}
