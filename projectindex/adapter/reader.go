package adapter

import (
	"context"

	graphapp "github.com/winezer0/codeindex/projectindex"
)

// existingReader lends query resources without owning persisted index generation.
type existingReader struct{ service *graphapp.Service }

// Prepare loads only an existing validated index; missing or stale indexes require CodeIndexUI.
func (reader existingReader) Prepare(ctx context.Context, root string, tests bool) (*graphapp.PreparedIndex, error) {
	return reader.service.Load(ctx, root, tests)
}

// NewLocalReader creates a consumer that never generates or updates the persisted index.
func NewLocalReader() (graphapp.Preparer, error) {
	service, err := newSnapshotService()
	if err != nil {
		return nil, err
	}
	return existingReader{service: service}, nil
}

// newSnapshotService shares private query snapshot assembly between consumer admission policies.
func newSnapshotService() (*graphapp.Service, error) {
	projects, err := NewLocalProjectService()
	if err != nil {
		return nil, err
	}
	dependencies := localDependencies()
	dependencies.Open = openSnapshot
	service, err := graphapp.NewService(dependencies, projects)
	if err != nil {
		return nil, err
	}
	return service, nil
}
