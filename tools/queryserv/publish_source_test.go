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
)

type publicationTestBackend struct {
	graph_store.ContextReadSessionProvider
	closed   atomic.Int32
	closeErr error
}

// Close records exact ownership transfers and exposes injected reclamation failures.
func (backend *publicationTestBackend) Close() error {
	backend.closed.Add(1)
	return backend.closeErr
}

// newPublicationTestSource builds a real Memory-backed public Session and publication source.
func newPublicationTestSource(t *testing.T) (*PublishSource, *Session, *publicationTestBackend) {
	t.Helper()
	backend := &publicationTestBackend{ContextReadSessionProvider: graph_memory.New()}
	source, err := NewPublishSource(backend)
	if err != nil {
		t.Fatal(err)
	}
	session, err := NewSession(SessionConfig{Source: source, Closer: source})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = session.Close() })
	return source, session, backend
}

// publicationTestIdentity obtains both identities through an actual leased public service.
func publicationTestIdentity(t *testing.T, session *Session) PublicationResult {
	t.Helper()
	var result PublicationResult
	err := session.WithService(t.Context(), func(service *Service) error {
		revision, err := service.AnalysisRevision(t.Context())
		if err != nil {
			return err
		}
		result.AnalysisRevision = revision.CacheKey()
		result.SnapshotIdentity, err = service.SnapshotIdentity(t.Context())
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return result
}

// TestPublishSourceRebuildRetainsCommittedCleanupFailure separates publication from reclamation.
func TestPublishSourceRebuildRetainsCommittedCleanupFailure(t *testing.T) {
	source, session, backend := newPublicationTestSource(t)
	before := publicationTestIdentity(t, session)
	closeErr := errors.New("injected retired backend close failure")
	backend.closeErr = closeErr
	next := &publicationTestBackend{ContextReadSessionProvider: graph_memory.New()}
	result, err := source.Publish(t.Context(), Publication{Mode: PublicationRebuiltRevision, ExpectedSnapshotIdentity: before.SnapshotIdentity, Backend: next})
	var failure *PublicationError
	if !result.Committed || !errors.Is(err, closeErr) || !errors.As(err, &failure) || failure.Result != result {
		t.Fatalf("commit=%+v error=%v", result, err)
	}
	if got := publicationTestIdentity(t, session); got.SnapshotIdentity != result.SnapshotIdentity || got.SnapshotIdentity == before.SnapshotIdentity {
		t.Fatalf("published identity=%+v result=%+v before=%+v", got, result, before)
	}
	if backend.closed.Load() != 1 || next.closed.Load() != 0 {
		t.Fatal("publication closed active storage or retained retired ownership")
	}
	if err := session.Close(); err != nil || next.closed.Load() != 1 {
		t.Fatalf("close=%v next closes=%d", err, next.closed.Load())
	}
}

// TestPublishSourceOverlayDetachesAndRetainsCleanupFailure covers query-only publication ownership.
func TestPublishSourceOverlayDetachesAndRetainsCleanupFailure(t *testing.T) {
	source, session, backend := newPublicationTestSource(t)
	before := publicationTestIdentity(t, session)
	closeErr := errors.New("injected temporary backend close failure")
	temporary := &publicationTestBackend{ContextReadSessionProvider: graph_memory.New(), closeErr: closeErr}
	facts := &graphquery.EnrichedFactSet{Revision: before.AnalysisRevision, GapCodes: []string{"original-gap"}}
	result, err := source.Publish(t.Context(), Publication{Mode: PublicationQueryOverlay, Backend: temporary, Facts: facts, ExpectedSnapshotIdentity: before.SnapshotIdentity})
	if !result.Committed || !errors.Is(err, closeErr) {
		t.Fatalf("result=%+v error=%v", result, err)
	}
	if result.AnalysisRevision != before.AnalysisRevision || result.SnapshotIdentity == before.SnapshotIdentity {
		t.Fatalf("base and overlay identities were conflated: %+v / %+v", result, before)
	}
	facts.GapCodes[0] = "caller-mutation"
	err = source.WithContextReadSessionFacts(t.Context(), func(_ graph_store.ContextReader, detached *graphquery.EnrichedFactSet) error {
		if detached.Origin != graphquery.FactOriginEnriched || detached.GapCodes[0] != "original-gap" {
			t.Fatalf("published facts changed: %+v", detached)
		}
		detached.GapCodes[0] = "borrower-mutation"
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := publicationTestIdentity(t, session); got.SnapshotIdentity != result.SnapshotIdentity {
		t.Fatalf("borrower mutated publication: %+v / %+v", got, result)
	}
	if temporary.closed.Load() != 1 || backend.closed.Load() != 0 {
		t.Fatal("overlay publication did not preserve base ownership")
	}
}

// TestPublishSourceRejectsInvalidPublication retains the active snapshot and every candidate failure.
func TestPublishSourceRejectsInvalidPublication(t *testing.T) {
	for _, name := range []string{"mode", "shape", "snapshot", "overlay_revision", "canceled", "closed"} {
		t.Run(name, func(t *testing.T) {
			source, session, backend := newPublicationTestSource(t)
			before := publicationTestIdentity(t, session)
			cleanupErr := errors.New("injected rejected candidate close failure")
			next := &publicationTestBackend{ContextReadSessionProvider: graph_memory.New(), closeErr: cleanupErr}
			value := Publication{Mode: PublicationRebuiltRevision, Backend: next}
			ctx := t.Context()
			var expected error
			switch name {
			case "mode":
				value.Mode = PublicationMode("invalid")
			case "shape":
				value.Facts = &graphquery.EnrichedFactSet{}
			case "snapshot":
				value.ExpectedSnapshotIdentity = "another-snapshot"
				expected = toolscontract.ErrRevisionMismatch
			case "overlay_revision":
				value.Mode = PublicationQueryOverlay
				value.Facts = &graphquery.EnrichedFactSet{Revision: "another-base-revision"}
				expected = toolscontract.ErrRevisionMismatch
			case "canceled":
				var cancel context.CancelFunc
				ctx, cancel = context.WithCancel(ctx)
				cancel()
				expected = context.Canceled
			case "closed":
				if err := source.Close(); err != nil {
					t.Fatal(err)
				}
				expected = ErrSessionClosed
			}
			result, err := source.Publish(ctx, value)
			if result.Committed || !errors.Is(err, cleanupErr) || next.closed.Load() != 1 {
				t.Fatalf("result=%+v error=%v closes=%d", result, err, next.closed.Load())
			}
			if expected != nil && !errors.Is(err, expected) {
				t.Fatalf("lost failure %v: %v", expected, err)
			}
			if name != "closed" && (publicationTestIdentity(t, session) != before || backend.closed.Load() != 0) {
				t.Fatal("rejected candidate changed or closed active storage")
			}
		})
	}
}

// TestPublishSourceCloseIsIdempotent retains the original error across repeated closes.
func TestPublishSourceCloseIsIdempotent(t *testing.T) {
	source, _, backend := newPublicationTestSource(t)
	backend.closeErr = errors.New("injected active backend close failure")
	for range 2 {
		if err := source.Close(); !errors.Is(err, backend.closeErr) {
			t.Fatalf("lost close error: %v", err)
		}
	}
	if backend.closed.Load() != 1 {
		t.Fatalf("backend closed %d times", backend.closed.Load())
	}
	if err := source.WithContextReadSession(t.Context(), func(graph_store.ContextReader) error { return nil }); !errors.Is(err, ErrSessionClosed) {
		t.Fatalf("closed source read=%v", err)
	}
}

// TestPublishSourceRejectsActiveBackend never reclaims storage still used by public queries.
func TestPublishSourceRejectsActiveBackend(t *testing.T) {
	source, session, backend := newPublicationTestSource(t)
	before := publicationTestIdentity(t, session)
	result, err := source.Publish(t.Context(), Publication{Mode: PublicationRebuiltRevision, Backend: backend})
	if err == nil || result.Committed || backend.closed.Load() != 0 || publicationTestIdentity(t, session) != before {
		t.Fatalf("active backend rejected incorrectly: %+v %v", result, err)
	}
}
