package queryserv

import (
	"context"
	"errors"
	"golang.org/x/sync/semaphore"
	"reflect"
	"sync"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/graphquery"
	"github.com/winezer0/codeindex/tools/toolscontract"
)

const publicationReadCapacity int64 = 1 << 60

// PublishSource owns one backend and its revision-bound immutable overlay.
// Query Sessions borrow this source; no callback may publish or close while holding its lease.
type PublishSource struct {
	leases   *semaphore.Weighted
	writer   sync.Mutex
	current  PublicationBackend
	facts    *graphquery.EnrichedFactSet
	closed   bool
	closeErr error
}

var _ SnapshotSource = (*PublishSource)(nil)
var _ graph_store.ContextReadSessionProvider = (*PublishSource)(nil)

// NewPublishSource takes ownership of a backend without opening another reader or database.
func NewPublishSource(backend PublicationBackend) (*PublishSource, error) {
	if backend == nil {
		return nil, toolscontract.ErrNilStore
	}
	return &PublishSource{current: backend, leases: semaphore.NewWeighted(publicationReadCapacity)}, nil
}

// WithContextReadSession borrows the base reader from the active publication.
func (source *PublishSource) WithContextReadSession(ctx context.Context, fn func(graph_store.ContextReader) error) error {
	if fn == nil {
		return errors.New(sessionCallbackRequired)
	}
	return source.WithContextReadSessionFacts(ctx, func(reader graph_store.ContextReader, _ *graphquery.EnrichedFactSet) error {
		return fn(reader)
	})
}

// WithContextReadSessionFacts keeps base storage and detached facts under one read lease.
func (source *PublishSource) WithContextReadSessionFacts(ctx context.Context, fn func(graph_store.ContextReader, *graphquery.EnrichedFactSet) error) error {
	if source == nil {
		return ErrSessionClosed
	}
	if ctx == nil {
		return graph_store.ErrNilContext
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if fn == nil {
		return errors.New(sessionCallbackRequired)
	}
	if err := source.leases.Acquire(ctx, 1); err != nil {
		return err
	}
	defer source.leases.Release(1)
	if source.closed {
		return ErrSessionClosed
	}
	facts := graphquery.CloneEnrichedFactSet(source.facts)
	return source.current.WithContextReadSession(ctx, func(reader graph_store.ContextReader) error { return fn(reader, facts) })
}

// Publish atomically installs validated storage or facts, then reclaims superseded ownership.
// A non-nil error may accompany Committed=true and must never cause blind publication retry.
func (source *PublishSource) Publish(ctx context.Context, value Publication) (PublicationResult, error) {
	if source == nil {
		return rejectPublication(value, ErrSessionClosed)
	}
	source.writer.Lock()
	defer source.writer.Unlock()
	return source.publish(ctx, value)
}

// publish waits for active readers, validates their exact snapshot and commits once.
func (source *PublishSource) publish(ctx context.Context, value Publication) (PublicationResult, error) {
	if samePublicationBackend(source.current, value.Backend) {
		return PublicationResult{}, &PublicationError{Cause: errors.New(publicationCurrentBackend)}
	}
	if ctx == nil {
		return rejectPublication(value, graph_store.ErrNilContext)
	}
	if err := source.leases.Acquire(ctx, publicationReadCapacity); err != nil {
		return rejectPublication(value, err)
	}
	if err := source.publicationPrecondition(ctx, value); err != nil {
		source.leases.Release(publicationReadCapacity)
		return rejectPublication(value, err)
	}
	result, facts, err := source.validatePublication(ctx, value)
	if err != nil {
		source.leases.Release(publicationReadCapacity)
		return rejectPublication(value, err)
	}
	retired := value.Backend
	if value.Mode == PublicationRebuiltRevision {
		retired, source.current = source.current, value.Backend
	}
	source.facts = facts
	result.Committed = true
	source.leases.Release(publicationReadCapacity)
	if retired != nil {
		if err := retired.Close(); err != nil {
			return result, &PublicationError{Result: result, Cause: err}
		}
	}
	return result, nil
}

// publicationPrecondition checks cancellation and source state immediately before validation.
func (source *PublishSource) publicationPrecondition(ctx context.Context, value Publication) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if source.closed {
		return ErrSessionClosed
	}
	return value.validate()
}

// validatePublication projects the proposed snapshot without allocating a query runtime.
func (source *PublishSource) validatePublication(ctx context.Context, value Publication) (PublicationResult, *graphquery.EnrichedFactSet, error) {
	var result PublicationResult
	var facts *graphquery.EnrichedFactSet
	err := source.current.WithContextReadSession(ctx, func(reader graph_store.ContextReader) error {
		active, err := publicationIdentity(ctx, reader, source.facts)
		if err != nil {
			return err
		}
		if value.ExpectedSnapshotIdentity != "" && value.ExpectedSnapshotIdentity != active.SnapshotIdentity {
			return toolscontract.ErrRevisionMismatch
		}
		if value.Mode == PublicationRebuiltRevision {
			return value.Backend.WithContextReadSession(ctx, func(next graph_store.ContextReader) error {
				result, err = publicationIdentity(ctx, next, nil)
				return err
			})
		}
		facts = graphquery.CloneEnrichedFactSet(value.Facts)
		facts.Origin = graphquery.FactOriginEnriched
		result, err = publicationIdentity(ctx, reader, facts)
		return err
	})
	if err == nil {
		err = ctx.Err()
	}
	return result, facts, err
}

// publicationIdentity uses the same overlay and snapshot contract as public query Sessions.
func publicationIdentity(ctx context.Context, reader graph_store.ContextReader, facts *graphquery.EnrichedFactSet) (PublicationResult, error) {
	revision, err := graph_store.CurrentAnalysisRevision(ctx, reader)
	if err != nil {
		return PublicationResult{}, err
	}
	projected, _, err := snapshotReader(ctx, reader, facts)
	if err != nil {
		return PublicationResult{}, err
	}
	identity, err := graph_store.CurrentSnapshotIdentity(ctx, projected)
	return PublicationResult{SnapshotIdentity: identity, AnalysisRevision: revision.CacheKey()}, err
}

// rejectPublication releases an uncommitted candidate and aggregates every close failure.
func rejectPublication(value Publication, cause error) (PublicationResult, error) {
	if value.Backend != nil {
		cause = errors.Join(cause, value.Backend.Close())
	}
	return PublicationResult{}, &PublicationError{Cause: cause}
}

// samePublicationBackend prevents a rejected transfer from closing active ownership.
func samePublicationBackend(left, right PublicationBackend) bool {
	if left == nil || right == nil {
		return false
	}
	typeOf := reflect.TypeOf(left)
	return typeOf == reflect.TypeOf(right) && typeOf.Comparable() && left == right
}

// Close waits for readers and publication, closes owned storage once, and preserves its error.
func (source *PublishSource) Close() error {
	if source == nil {
		return nil
	}
	source.writer.Lock()
	defer source.writer.Unlock()
	if err := source.leases.Acquire(context.Background(), publicationReadCapacity); err != nil {
		return err
	}
	defer source.leases.Release(publicationReadCapacity)
	if source.closed {
		return source.closeErr
	}
	source.closed = true
	source.closeErr = source.current.Close()
	source.current, source.facts = nil, nil
	return source.closeErr
}
