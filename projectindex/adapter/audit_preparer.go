package adapter

import (
	"context"

	graphapp "github.com/winezer0/codeindex/projectindex"
)

// auditPreparer creates only missing indexes before lending a private query snapshot.
type auditPreparer struct{ service *graphapp.Service }

// Prepare preserves existing indexes, including invalid ones, and propagates admission errors.
func (preparer auditPreparer) Prepare(ctx context.Context, root string, tests bool) (*graphapp.PreparedIndex, error) {
	return preparer.service.CreateMissing(ctx, root, tests)
}

// NewLocalAuditPreparer creates missing persisted facts and queries an isolated audit snapshot.
func NewLocalAuditPreparer() (graphapp.Preparer, error) {
	service, err := newSnapshotService()
	if err != nil {
		return nil, err
	}
	return auditPreparer{service: service}, nil
}
