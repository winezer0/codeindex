package queryserv

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/graphquery"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

type sessionTestSource struct {
	reader          graph_store.ContextReader
	facts           *graphquery.EnrichedFactSet
	reads           atomic.Int32
	closes          atomic.Int32
	active          atomic.Bool
	closeDuringRead atomic.Bool
	closeErr        error
}

// WithContextReadSession supplies a tracked borrowed reader.
func (s *sessionTestSource) WithContextReadSession(ctx context.Context, fn func(graph_store.ContextReader) error) error {
	return s.WithContextReadSessionFacts(ctx, func(reader graph_store.ContextReader, _ *graphquery.EnrichedFactSet) error { return fn(reader) })
}

// WithContextReadSessionFacts binds test facts to the same lease as their base graph.
func (s *sessionTestSource) WithContextReadSessionFacts(ctx context.Context, fn func(graph_store.ContextReader, *graphquery.EnrichedFactSet) error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.reads.Add(1)
	s.active.Store(true)
	defer s.active.Store(false)
	return fn(s.reader, s.facts)
}

// Close records whether source ownership was respected.
func (s *sessionTestSource) Close() error {
	s.closes.Add(1)
	s.closeDuringRead.Store(s.active.Load())
	return s.closeErr
}

// TestSessionSharesOneLeaseAndSyntaxOwner checks compound calls and borrowed close behavior.
func TestSessionSharesOneLeaseAndSyntaxOwner(t *testing.T) {
	source := &sessionTestSource{reader: graph_memory.New()}
	session, err := NewSession(SessionConfig{Source: source})
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := session.WithService(t.Context(), func(service *Service) error {
			if service.syntaxRuntime != session.runtime || service.ownsSyntaxRuntime {
				t.Fatal("service acquired another syntax owner")
			}
			if err := service.CloseSourceOperations(); err != nil {
				return err
			}
			first, err := service.graphQueryEngine(t.Context())
			if err != nil {
				return err
			}
			second, err := service.graphQueryEngine(t.Context())
			if first != second {
				t.Fatal("compound query rebuilt its projection engine")
			}
			return err
		}); err != nil {
			t.Fatal(err)
		}
	}
	if source.reads.Load() != 2 || session.runtime.syntaxClosed {
		t.Fatal("borrowed service changed resource ownership")
	}
	if err := session.Close(); err != nil {
		t.Fatal(err)
	}
	if err := session.Close(); err != nil {
		t.Fatal(err)
	}
	if source.closes.Load() != 0 || !session.runtime.syntaxClosed {
		t.Fatal("borrowed source was closed or syntax owner leaked")
	}
	if err := session.WithService(t.Context(), func(*Service) error { return nil }); !errors.Is(err, ErrSessionClosed) {
		t.Fatalf("closed query = %v", err)
	}
}

// TestSessionOwnedCloseWaitsForActiveLease checks concurrent shutdown and stable repeated close errors.
func TestSessionOwnedCloseWaitsForActiveLease(t *testing.T) {
	closeFailure := errors.New("source close failed")
	source := &sessionTestSource{reader: graph_memory.New(), closeErr: closeFailure}
	session, err := NewSession(SessionConfig{Source: source, Closer: source})
	if err != nil {
		t.Fatal(err)
	}
	entered, release := make(chan struct{}), make(chan struct{})
	queried := make(chan error, 1)
	go func() {
		queried <- session.WithService(t.Context(), func(*Service) error { close(entered); <-release; return nil })
	}()
	<-entered
	closed := make(chan error, 1)
	go func() { closed <- session.Close() }()
	close(release)
	if err := <-queried; err != nil {
		t.Fatal(err)
	}
	if err := <-closed; !errors.Is(err, closeFailure) {
		t.Fatal(err)
	}
	if err := session.Close(); !errors.Is(err, closeFailure) {
		t.Fatal(err)
	}
	if source.closes.Load() != 1 || source.closeDuringRead.Load() {
		t.Fatal("source closed twice or before its lease ended")
	}
}

// TestSessionOverlayUsesPublicQueriesAndSnapshotIdentity covers discovery, paths, mutation and stale IDs.
func TestSessionOverlayUsesPublicQueriesAndSnapshotIdentity(t *testing.T) {
	graph := graph_memory.New()
	if err := graph.AddBatchContext(t.Context(), []*basetypes.Node{{ID: "source", Kind: basetypes.KindFunction}, {ID: "sink", Kind: basetypes.KindFunction}}, nil); err != nil {
		t.Fatal(err)
	}
	revision, err := graph_store.CurrentAnalysisRevision(t.Context(), graph)
	if err != nil {
		t.Fatal(err)
	}
	source := &sessionTestSource{reader: graph, facts: &graphquery.EnrichedFactSet{Revision: revision.CacheKey(),
		Edges: []*basetypes.Edge{{From: "source", To: "sink", Kind: basetypes.EdgeValueFlow, Origin: basetypes.OriginASTInferred}}}}
	session, err := NewSession(SessionConfig{Source: source})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = session.Close() })
	var first toolscontract.FlowPathResult
	req := toolscontract.FlowPathRequest{SourceIDs: []string{"source"}, TargetIDs: []string{"sink"}, FlowQueryOptions: toolscontract.FlowQueryOptions{Profile: basetypes.FlowData}}
	if err := session.WithService(t.Context(), func(service *Service) error {
		var err error
		first, err = service.QueryFlowPaths(t.Context(), req)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if len(first.Paths) != 1 || first.SnapshotIdentity == "" || first.SnapshotIdentity == revision.CacheKey() {
		t.Fatalf("public overlay evidence = %+v", first)
	}
	if edges, err := graph.GetOutEdgesContext(t.Context(), "source"); err != nil || len(edges) != 0 {
		t.Fatalf("persisted graph was changed: %v %v", edges, err)
	}
	source.facts.GapCodes = []string{"new_diagnostic"}
	req.ExpectedSnapshotIdentity = first.SnapshotIdentity
	if err := session.WithService(t.Context(), func(service *Service) error {
		_, err := service.QueryFlowPaths(t.Context(), req)
		return err
	}); !errors.Is(err, toolscontract.ErrRevisionMismatch) {
		t.Fatalf("changed overlay reused old endpoint snapshot: %v", err)
	}
	source.facts.Revision = "old_graph"
	if err := session.WithService(t.Context(), func(*Service) error { t.Fatal("stale overlay was admitted"); return nil }); !errors.Is(err, toolscontract.ErrRevisionMismatch) {
		t.Fatalf("stale overlay = %v", err)
	}
}

// TestSessionValidationAndCallbackFailure preserves errors and admits later retries.
func TestSessionValidationAndCallbackFailure(t *testing.T) {
	if _, err := NewSession(SessionConfig{}); !errors.Is(err, toolscontract.ErrNilStore) {
		t.Fatal(err)
	}
	source := &sessionTestSource{reader: graph_memory.New()}
	session, err := NewSession(SessionConfig{Source: source})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = session.Close() })
	if err := session.WithService(t.Context(), nil); err == nil {
		t.Fatal("nil callback admitted")
	}
	cancelled, cancel := context.WithCancel(t.Context())
	cancel()
	if err := session.WithService(cancelled, func(*Service) error { t.Fatal("cancelled callback invoked"); return nil }); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	failure := errors.New("query failed")
	if err := session.WithService(t.Context(), func(*Service) error { return failure }); !errors.Is(err, failure) {
		t.Fatal(err)
	}
	if err := session.WithService(t.Context(), func(*Service) error { return nil }); err != nil {
		t.Fatal(err)
	}
}
