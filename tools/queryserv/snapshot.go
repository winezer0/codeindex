package queryserv

import (
	"context"
	"fmt"

	"github.com/winezer0/codeindex/analysiscontract"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/tools/toolscontract"
)

const querySnapshotMismatch = "%w: expected query snapshot %q, got %q"

// querySnapshotIdentity checks cancellation and expected identity before issuing graph reads.
func (s *Service) querySnapshotIdentity(ctx context.Context, expected string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	identity, err := s.SnapshotIdentity(ctx)
	if err != nil {
		return "", err
	}
	if expected != "" && expected != identity {
		return "", fmt.Errorf(querySnapshotMismatch, toolscontract.ErrRevisionMismatch, expected, identity)
	}
	return identity, nil
}

// AnalysisRevision returns the persistent base identity independently of query-scoped overlays.
func (s *Service) AnalysisRevision(ctx context.Context) (analysiscontract.Revision, error) {
	return graph_store.CurrentAnalysisRevision(ctx, s.store)
}

// SnapshotIdentity returns the full graph/overlay identity of this borrowed query service.
func (s *Service) SnapshotIdentity(ctx context.Context) (string, error) {
	return graph_store.CurrentSnapshotIdentity(ctx, s.store)
}
