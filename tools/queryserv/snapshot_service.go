package queryserv

import (
	"context"
	"fmt"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/graphquery"
	"github.com/winezer0/codeindex/graph/graphquery/traverse"
	"github.com/winezer0/codeindex/tools/toolscontract"
)

// SnapshotConfig binds query operations to an existing backend lease.
// A nil Runtime creates service-owned source resources; the reader is always borrowed.
type SnapshotConfig struct {
	Reader           graph_store.ContextReader
	Facts            *graphquery.EnrichedFactSet
	Root             string
	Runtime          *SourceOperationRuntime
	ResultReferences toolscontract.ResultReferenceStore
	PathArchive      PathArchive
}

// NewSnapshotService assembles one immutable overlay without opening or leasing another backend.
// The caller must keep the reader lease alive until all service operations finish.
func NewSnapshotService(ctx context.Context, config SnapshotConfig) (*Service, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if config.Reader == nil {
		return nil, toolscontract.ErrNilStore
	}
	reader, overlay, err := snapshotReader(ctx, config.Reader, config.Facts)
	if err != nil {
		return nil, err
	}
	var service *Service
	if config.Runtime != nil {
		service, err = NewServiceWithSyntaxRuntime(reader, config.Root, config.Runtime)
	} else {
		service, err = NewServiceWithRoot(reader, config.Root)
	}
	if err != nil {
		return nil, err
	}
	service.persistedStore = config.Reader
	service.resultReferences = config.ResultReferences
	service.pathArchive = config.PathArchive
	service.archiveOverlay = overlay
	return service, nil
}

// snapshotReader validates the base identity before attaching detached enriched facts.
func snapshotReader(ctx context.Context, reader graph_store.ContextReader, facts *graphquery.EnrichedFactSet) (graph_store.ContextReader, *graphquery.EnrichedFactSet, error) {
	if facts == nil {
		return reader, nil, nil
	}
	revision, err := graph_store.CurrentAnalysisRevision(ctx, reader)
	if err != nil {
		return nil, nil, err
	}
	if facts.Revision != revision.CacheKey() {
		return nil, nil, fmt.Errorf(sessionOverlayRevisionMismatch, toolscontract.ErrRevisionMismatch, facts.Revision, revision.CacheKey())
	}
	snapshot := graphquery.CloneEnrichedFactSet(facts)
	snapshot.Origin = graphquery.FactOriginEnriched
	view, err := traverse.NewGraphViewWithFacts(reader, *snapshot)
	if err != nil {
		return nil, nil, err
	}
	fullReader, ok := view.ContextReader().(graph_store.ContextReader)
	if !ok {
		return nil, nil, graph_store.ErrContextReaderUnavailable
	}
	return fullReader, snapshot, nil
}
