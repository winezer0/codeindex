// Package enrich orchestrates Phase2 deterministic graph enrichment.
package enrich

import (
	"context"
	"errors"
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
	Graph        graph_store.ContextGraphWriter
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
func Run(input Input) (int, error) {
	if input.Graph == nil {
		return 0, nil
	}
	ctx := input.Context
	if ctx == nil {
		return 0, errors.New("enrich: nil context")
	}
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	total := 0
	if err := moduleenrich.Materialize(moduleenrich.MaterializeInput{
		Context:       ctx,
		Graph:         input.Graph,
		Specs:         input.Specs,
		Workspace:     input.Workspace,
		Members:       input.Members,
		OwnModulePath: ownModulePath(input.PackageIndex),
	}); err != nil {
		return total, err
	}
	count, err := tsaliaslink.Resolve(tsaliaslink.Input{
		Context:    ctx,
		Graph:      input.Graph,
		Cache:      input.TSAliasCache,
		RepoPrefix: input.RepoPrefix,
		RootPath:   input.RootPath,
		Logger:     input.Logger,
	})
	if err != nil {
		return total, err
	}
	total += count
	if err := ctx.Err(); err != nil {
		return total, err
	}
	count, err = ResolveImports(ctx, input.Graph, input.PackageIndex)
	if err != nil {
		return total, err
	}
	total += count
	return total, nil
}

// ResolveImports performs deterministic linking of import paths to graph nodes.
func ResolveImports(ctx context.Context, g graph_store.ContextGraphWriter, idx *pkgindex.PackageIndex) (int, error) {
	if g == nil {
		return 0, nil
	}
	total := 0
	steps := []func(context.Context, graph_store.ContextGraphWriter) (int, error){
		importlink.ResolveRelativeImports,
		importlink.ResolveFileImports,
		importlink.ResolveNPMImports,
		importlink.ResolveWorkspaceImports,
		importlink.ResolveGoModuleImports,
	}
	for _, step := range steps {
		count, err := step(ctx, g)
		if err != nil {
			return total, err
		}
		total += count
	}
	if idx != nil {
		count, err := importlink.ResolveProjectInternalImports(ctx, g, idx)
		if err != nil {
			return total, err
		}
		total += count
	}
	count, err := importlink.ResolveExternalImports(ctx, g)
	if err != nil {
		return total, err
	}
	total += count
	return total, nil
}

func ownModulePath(idx *pkgindex.PackageIndex) string {
	if idx == nil {
		return ""
	}
	return idx.ModulePath()
}
