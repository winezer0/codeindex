package flowquery

import (
	"context"
	"fmt"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/tools/toolscontract"
)

const expectedSnapshotMismatch = "%w: expected snapshot %s, got %s"

// validateSnapshot prevents using endpoint IDs from another overlay on the same base graph.
func (s *Service) validateSnapshot(ctx context.Context, expected string) error {
	if expected == "" {
		return nil
	}
	actual, err := graph_store.CurrentSnapshotIdentity(ctx, s.store)
	if err != nil {
		return err
	}
	if actual != expected {
		return fmt.Errorf(expectedSnapshotMismatch, toolscontract.ErrRevisionMismatch, expected, actual)
	}
	return nil
}
