package endpoint

import (
	"context"

	"github.com/winezer0/codeindex/tools/toolscontract"
)

// hydratePatternCandidates restores only matched nodes under the enumerated snapshot.
// Failed reads retain diagnostic identities but never become a successful preparation.
func hydratePatternCandidates(ctx context.Context, source Source, result *Result, start int, identity string) error {
	if start == len(result.Candidates) {
		return nil
	}
	if identity == "" {
		return toolscontract.ErrRevisionMismatch
	}
	ids := make([]string, 0, len(result.Candidates)-start)
	for _, candidate := range result.Candidates[start:] {
		ids = append(ids, candidate.Node.ID)
	}
	batch, err := source.GetNodes(ctx, toolscontract.NodeBatchRequest{IDs: ids, ExpectedSnapshotIdentity: identity})
	if err != nil {
		return err
	}
	if batch.SnapshotIdentity != identity {
		return toolscontract.ErrRevisionMismatch
	}
	if len(batch.MissingIDs) > 0 || len(batch.Nodes) != len(ids) {
		return toolscontract.ErrNodeNotFound
	}
	for i, node := range batch.Nodes {
		if node.ID != ids[i] {
			return toolscontract.ErrRevisionMismatch
		}
	}
	for i, node := range batch.Nodes {
		result.Candidates[start+i].Node = node
	}
	return nil
}
