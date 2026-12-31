// Package adapter provides local graph-index infrastructure.
package adapter

import (
	"context"

	"github.com/winezer0/codeindex/graph/graph_sqlite"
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

// localDependencies supplies the validated read-only index owner.
func localDependencies() graphapp.Dependencies {
	return graphapp.Dependencies{
		PathArchive: func(path string) (codequery.PathArchive, error) {
			return graph_sqlite.NewPathArchive(path, graph_sqlite.DefaultPathArchiveLimits())
		},
		Open: func(ctx context.Context, path string) (codequery.PublicationBackend, error) {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			return graph_sqlite.OpenReadOnlyValidated(path)
		},
	}
}
