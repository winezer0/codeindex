package queryserv

import (
	"context"
	"errors"
	"io"
	"sync"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/graphquery"
	"github.com/winezer0/codeindex/tools/toolscontract"
)

const (
	sessionClosedMessage           = "codeindex query session is closed"
	sessionCallbackRequired        = "codeindex query callback is required"
	sessionOverlayRevisionMismatch = "%w: overlay revision %q does not match reader %q"
)

// ErrSessionClosed indicates that a resource owner no longer admits new queries.
var ErrSessionClosed = errors.New(sessionClosedMessage)

// SnapshotSource supplies a reader and its overlay under the same backend lease.
type SnapshotSource interface {
	WithContextReadSessionFacts(context.Context, func(graph_store.ContextReader, *graphquery.EnrichedFactSet) error) error
}

// SessionConfig defines one query resource owner; a nil Closer denotes a borrowed source.
type SessionConfig struct {
	Root             string
	Source           graph_store.ContextReadSessionProvider
	Closer           io.Closer
	ResultReferences toolscontract.ResultReferenceStore
	PathArchive      PathArchive
}

// Session owns parser resources while borrowing a fresh, revision-fixed reader for each atomic query.
// Callbacks must not retain the service or request a backend write or upgrade before returning.
type Session struct {
	mu               sync.RWMutex
	root             string
	source           graph_store.ContextReadSessionProvider
	closer           io.Closer
	runtime          *SourceOperationRuntime
	resultReferences toolscontract.ResultReferenceStore
	pathArchive      PathArchive
	ownedResults     *ownedResultReferences
	queries          *sessionQueries
	closed           bool
	closeErr         error
}

// NewSession creates one public query owner without opening another backend.
func NewSession(config SessionConfig) (*Session, error) {
	if config.Source == nil {
		return nil, toolscontract.ErrNilStore
	}
	session := &Session{root: config.Root, source: config.Source, closer: config.Closer, runtime: NewSourceOperationRuntime(), queries: newSessionQueries(), resultReferences: config.ResultReferences, pathArchive: config.PathArchive}
	if session.resultReferences == nil {
		session.ownedResults = &ownedResultReferences{}
		session.resultReferences = session.ownedResults
	}
	return session, nil
}

// WithService executes related queries on one leased graph and one lazily built projection engine.
func (s *Session) WithService(ctx context.Context, fn func(*Service) error) error {
	if s == nil {
		return ErrSessionClosed
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if fn == nil {
		return errors.New(sessionCallbackRequired)
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.closed {
		return ErrSessionClosed
	}
	if source, ok := s.source.(SnapshotSource); ok {
		return source.WithContextReadSessionFacts(ctx, func(reader graph_store.ContextReader, facts *graphquery.EnrichedFactSet) error {
			return s.withSnapshot(ctx, reader, facts, fn)
		})
	}
	return s.source.WithContextReadSession(ctx, func(reader graph_store.ContextReader) error {
		return s.withSnapshot(ctx, reader, nil, fn)
	})
}

// withSnapshot binds discovery, source and flow operations to the same overlay reader.
func (s *Session) withSnapshot(ctx context.Context, reader graph_store.ContextReader, facts *graphquery.EnrichedFactSet, fn func(*Service) error) error {
	service, err := NewSnapshotService(ctx, SnapshotConfig{Reader: reader, Facts: facts, Root: s.root, Runtime: s.runtime, ResultReferences: s.resultReferences, PathArchive: s.pathArchive})
	if err != nil {
		return err
	}
	// Revision-only custom readers cannot prove backend ownership, including under an overlay.
	if _, complete := reader.(graph_store.ContextSnapshotIdentityReader); complete {
		service.queries = s.queries
	}
	return fn(service)
}

// Close waits for active callbacks, closes owned resources once, and never closes a borrowed source.
func (s *Session) Close() error {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return s.closeErr
	}
	s.closed = true
	s.queries.close()
	s.closeErr = s.runtime.CloseSourceOperations()
	if s.ownedResults != nil {
		s.closeErr = errors.Join(s.closeErr, s.ownedResults.Close())
	}
	if s.closer != nil {
		s.closeErr = errors.Join(s.closeErr, s.closer.Close())
	}
	return s.closeErr
}
