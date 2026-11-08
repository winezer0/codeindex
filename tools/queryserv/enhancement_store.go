package queryserv

import (
	"context"
	"errors"

	"github.com/winezer0/codeindex/graph/enrichment"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/graphquery"
)

const enhancementOwnerRequired = "codeindex enhancement requires the shared session and publication source"

// EnhancementStore binds enhancement writes to an existing shared query Session.
// It never creates, closes or retains a second query service or database handle.
type EnhancementStore struct {
	queries *Session
	source  *PublishSource
}

// NewEnhancementStore borrows owners assembled by the composition root.
func NewEnhancementStore(queries *Session, source *PublishSource) (*EnhancementStore, error) {
	if queries == nil || source == nil {
		return nil, errors.New(enhancementOwnerRequired)
	}
	return &EnhancementStore{queries: queries, source: source}, nil
}

// CaptureEnhancement captures base revision, complete identity and facts under one lease.
func (store *EnhancementStore) CaptureEnhancement(ctx context.Context) (enrichment.Snapshot, error) {
	var result enrichment.Snapshot
	err := store.source.WithContextReadSessionFacts(ctx, func(reader graph_store.ContextReader, facts *graphquery.EnrichedFactSet) error {
		identity, err := publicationIdentity(ctx, reader, facts)
		if err != nil {
			return err
		}
		result = enrichment.Snapshot{Identity: identity.SnapshotIdentity, Revision: identity.AnalysisRevision, Facts: facts}
		return nil
	})
	return result, err
}

// ResolveFullValueFlowCandidates uses the public query runtime's bounded native discovery.
func (store *EnhancementStore) ResolveFullValueFlowCandidates(ctx context.Context, ids []string, budget enrichment.FullValueFlowBudget) ([]enrichment.FullValueFlowCandidate, error) {
	var candidates []enrichment.FullValueFlowCandidate
	err := store.queries.WithService(ctx, func(service *Service) error {
		result, err := service.DiscoverValueFlowCandidates(ctx, enrichment.DiscoveryRequest(ids, budget))
		if err != nil {
			return err
		}
		candidates, err = enrichment.CandidatesFromDiscovery(result)
		return err
	})
	return candidates, err
}

// PublishEnhancement publishes only against the captured complete query snapshot.
func (store *EnhancementStore) PublishEnhancement(ctx context.Context, expected string, facts *graphquery.EnrichedFactSet) error {
	_, err := store.source.Publish(ctx, Publication{Mode: PublicationQueryOverlay, ExpectedSnapshotIdentity: expected, Facts: facts})
	return err
}

var _ enrichment.Store = (*EnhancementStore)(nil)
