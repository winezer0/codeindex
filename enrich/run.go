// Package enrich orchestrates Phase2 deterministic graph enrichment.
package enrich

import (
	"context"
	"github.com/winezer0/codeindex/enrich/importlink"
	moduleenrich "github.com/winezer0/codeindex/enrich/modulelink"
	"github.com/winezer0/codeindex/enrich/tsaliaslink"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/precontext/manifest"
	"github.com/winezer0/codeindex/precontext/pkgindex"
	"github.com/winezer0/codeindex/precontext/tsalias"
	"github.com/winezer0/codeindex/precontext/workspace"
	"go.uber.org/zap"
)

// Input represents the context required for Phase2 enrich.
type Input struct {
	Context      context.Context
	Graph        graph_store.Store
	Specs        []manifest.Spec
	Workspace    *workspace.WorkspaceManifest
	Members      []workspace.WorkspaceMember
	PackageIndex *pkgindex.PackageIndex
	TSAliasCache *tsalias.Cache
	RepoPrefix   string
	RootPath     string
	Logger       *zap.Logger
}

// Run performs deterministic graph enrichment without resolving UNRS semantic placeholders.
func Run(input Input) int {
	if input.Graph == nil {
		return 0
	}
	ctx := input.Context
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return 0
	}
	total := 0
	moduleenrich.Materialize(moduleenrich.MaterializeInput{
		Context:       ctx,
		Graph:         input.Graph,
		Specs:         input.Specs,
		Workspace:     input.Workspace,
		Members:       input.Members,
		OwnModulePath: ownModulePath(input.PackageIndex),
	})
	total += tsaliaslink.Resolve(tsaliaslink.Input{
		Context:    ctx,
		Graph:      input.Graph,
		Cache:      input.TSAliasCache,
		RepoPrefix: input.RepoPrefix,
		RootPath:   input.RootPath,
		Logger:     input.Logger,
	})
	if err := ctx.Err(); err != nil {
		return total
	}
	total += ResolveImports(ctx, input.Graph, input.PackageIndex)
	return total
}

// ResolveImports performs deterministic linking of import paths to graph nodes.
func ResolveImports(ctx context.Context, g graph_store.Store, idx *pkgindex.PackageIndex) int {
	if g == nil {
		return 0
	}
	total := 0
	total += importlink.ResolveRelativeImports(ctx, g)
	total += importlink.ResolveFileImports(ctx, g)
	total += importlink.ResolveNPMImports(ctx, g)
	total += importlink.ResolveWorkspaceImports(ctx, g)
	total += importlink.ResolveGoModuleImports(ctx, g)
	if idx != nil {
		total += importlink.ResolveProjectInternalImports(ctx, g, idx)
	}
	total += importlink.ResolveExternalImports(ctx, g)
	return total
}

func ownModulePath(idx *pkgindex.PackageIndex) string {
	if idx == nil {
		return ""
	}
	return idx.ModulePath()
}
