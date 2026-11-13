// Package adapter provides local graph-index infrastructure.
package adapter

import (
	"context"

	"github.com/winezer0/codeindex/graph/enrichment"
	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/indexprep/valueflow"
	graphapp "github.com/winezer0/codeindex/projectindex"
	codequery "github.com/winezer0/codeindex/tools/queryserv"
)

// NewLocalPreparer creates the production local graph-index preparer.
func NewLocalPreparer() (graphapp.Preparer, error) {
	return newLocalService()
}

// NewLocalLoader opens published graph facts without owning index writes.
func NewLocalLoader() (graphapp.Loader, error) {
	return newLocalService()
}

// newLocalService shares native dependency assembly for the distinct lifecycle ports.
func newLocalService() (*graphapp.Service, error) {
	projects, err := NewLocalProjectService()
	if err != nil {
		return nil, err
	}
	return graphapp.NewService(localDependencies(), projects)
}

// localDependencies supplies native query and in-memory enhancement ports.
func localDependencies() graphapp.Dependencies {
	return graphapp.Dependencies{
		Open: func(ctx context.Context, path string) (codequery.PublicationBackend, error) {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			return graph_sqlite.OpenReadOnlyValidated(path)
		},
		Producer: func(codeRoot string, includeTestFiles bool) enrichment.Producer {
			return valueflow.Producer{Root: codeRoot, IncludeTestFiles: includeTestFiles}
		},
	}
}
