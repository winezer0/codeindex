package enrichment

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graphquery"
	"github.com/winezer0/codeindex/tools/toolscontract"
)

// TestNativeEnhancementDiscovered skips duplicate traversal and enforces the original complete snapshot.
func TestNativeEnhancementDiscovered(t *testing.T) {
	for _, snapshot := range []string{"snapshot", "stale"} {
		t.Run(snapshot, func(t *testing.T) {
			store := &enhancementTestStore{snapshot: Snapshot{Identity: "snapshot", Revision: "revision"}, discoveryErr: errors.New("discovery must not repeat")}
			productions := 0
			coordinator := testEnhancement(t, store, func(context.Context, BuildRequest) (*graphquery.EnrichedFactSet, error) {
				productions++
				return &graphquery.EnrichedFactSet{}, nil
			})
			err := coordinator.UpgradeDiscovered(t.Context(), DiscoveredRequest{SnapshotIdentity: snapshot,
				BuildRequest: BuildRequest{Candidates: []FullValueFlowCandidate{{FilePath: "main.go", FunctionID: "owner", Revision: "revision"}}},
				Truncation:   toolscontract.QueryTruncation{Truncated: true, Reasons: []string{graphquery.TruncationMaxCandidates}}})
			if snapshot == "stale" {
				require.ErrorIs(t, err, toolscontract.ErrRevisionMismatch)
				require.Zero(t, productions)
				require.Zero(t, store.publications)
				return
			}
			require.NoError(t, err)
			require.Equal(t, 1, productions)
			require.Equal(t, 1, store.publications)
			require.Equal(t, []string{graphquery.GapCandidateDiscoveryIncomplete, graphquery.TruncationMaxCandidates}, store.published.GapCodes)
		})
	}
}
