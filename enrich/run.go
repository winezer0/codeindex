// Package enrich orchestrates Phase2 deterministic graph enrichment.
package enrich

import (
	"context"
	"errors"
	"log/slog"

	moduleenrich "github.com/winezer0/codeindex/enrich/modulelink"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/precontext/pkgindex"
	"github.com/winezer0/codeindex/precontext/tsalias"
	"github.com/winezer0/codeindex/precontext/workspace"
	"github.com/winezer0/parser/basetypes"
)

// Input represents the context required for Phase2 enrich.
type Input struct {
	Context       context.Context
	Graph         graph_store.ContextGraphWriter
	ManifestSpecs []moduleenrich.ManifestSpecGroup
	Workspace     *workspace.WorkspaceManifest
	Members       []workspace.WorkspaceMember
	PackageIndex  *pkgindex.PackageIndex
	TSAliasCache  *tsalias.Cache
	RepoPrefix    string
	RootPath      string
	Logger        *slog.Logger
	// ClassifyDiscoveredFile applies caller-owned classification at file production.
	ClassifyDiscoveredFile func(*basetypes.Node)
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
	if err := moduleenrich.MaterializeContext(moduleenrich.MaterializeInput{
		Context:                ctx,
		Graph:                  input.Graph,
		ManifestSpecs:          input.ManifestSpecs,
		Workspace:              input.Workspace,
		Members:                input.Members,
		ClassifyDiscoveredFile: input.ClassifyDiscoveredFile,
	}); err != nil {
		return total, err
	}
	return total, nil
}
