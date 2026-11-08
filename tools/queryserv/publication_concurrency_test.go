package queryserv

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/graphquery"
)

// TestPublishSourceCancellationDuringReadLease reclaims only rejected ownership before readers exit.
func TestPublishSourceCancellationDuringReadLease(t *testing.T) {
	source, session, backend := newPublicationTestSource(t)
	before := publicationTestIdentity(t, session)
	entered, release := make(chan struct{}), make(chan struct{})
	readDone := make(chan error, 1)
	go func() {
		readDone <- source.WithContextReadSession(t.Context(), func(graph_store.ContextReader) error { close(entered); <-release; return nil })
	}()
	<-entered
	ctx, cancel := context.WithCancel(t.Context())
	next := &publicationTestBackend{ContextReadSessionProvider: graph_memory.New()}
	publishDone := make(chan error, 1)
	go func() {
		_, err := source.Publish(ctx, Publication{Mode: PublicationRebuiltRevision, ExpectedSnapshotIdentity: before.SnapshotIdentity, Backend: next})
		publishDone <- err
	}()
	cancel()
	select {
	case err := <-publishDone:
		if !errors.Is(err, context.Canceled) {
			t.Errorf("canceled publish=%v", err)
		}
	case <-time.After(5 * time.Second):
		close(release)
		t.Fatal("canceled publication waited for an unrelated reader")
	}
	if next.closed.Load() != 1 || backend.closed.Load() != 0 {
		t.Errorf("rejected closes=%d active closes=%d", next.closed.Load(), backend.closed.Load())
	}
	close(release)
	if err := <-readDone; err != nil {
		t.Fatal(err)
	}
	if got := publicationTestIdentity(t, session); got != before {
		t.Fatalf("canceled publication changed identity: %+v", got)
	}
}

// TestPublishSourceCloseWaitsForReaders closes active storage exactly after its last read lease.
func TestPublishSourceCloseWaitsForReaders(t *testing.T) {
	source, _, backend := newPublicationTestSource(t)
	entered, release := make(chan struct{}), make(chan struct{})
	done := make(chan error, 1)
	go func() {
		done <- source.WithContextReadSession(t.Context(), func(graph_store.ContextReader) error { close(entered); <-release; return nil })
	}()
	<-entered
	closed := make(chan error, 1)
	go func() { closed <- source.Close() }()
	if backend.closed.Load() != 0 {
		t.Fatal("storage closed under active reader")
	}
	close(release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if err := <-closed; err != nil {
		t.Fatal(err)
	}
	if backend.closed.Load() != 1 {
		t.Fatalf("closes=%d", backend.closed.Load())
	}
}

// TestPublicationPublicErrorAndShape covers validation and explicit commit/error observability.
func TestPublicationPublicErrorAndShape(t *testing.T) {
	if _, err := NewPublishSource(nil); err == nil {
		t.Fatal("nil backend accepted")
	}
	for _, value := range []Publication{{Mode: PublicationRebuiltRevision}, {Mode: PublicationRebuiltRevision, Backend: &publicationTestBackend{}, Facts: &graphquery.EnrichedFactSet{}}, {Mode: PublicationQueryOverlay}, {Mode: "unknown"}} {
		if err := value.validate(); err == nil {
			t.Fatalf("invalid shape accepted: %+v", value)
		}
	}
	failure := &PublicationError{Result: PublicationResult{Committed: true}}
	if failure.Error() != publicationFailure || !failure.PublicationCommitted() || failure.Unwrap() != nil {
		t.Fatalf("failure=%+v", failure)
	}
	if err := (*PublishSource)(nil).Close(); err != nil {
		t.Fatal(err)
	}
	if err := (*PublishSource)(nil).WithContextReadSessionFacts(t.Context(), nil); !errors.Is(err, ErrSessionClosed) {
		t.Fatal(err)
	}
	source, _, _ := newPublicationTestSource(t)
	if err := source.WithContextReadSession(t.Context(), nil); err == nil {
		t.Fatal("nil callback accepted")
	}
	if err := source.WithContextReadSessionFacts(nil, func(graph_store.ContextReader, *graphquery.EnrichedFactSet) error { return nil }); !errors.Is(err, graph_store.ErrNilContext) {
		t.Fatal(err)
	}
	if _, err := source.Publish(nil, Publication{Mode: PublicationQueryOverlay, Facts: &graphquery.EnrichedFactSet{}}); !errors.Is(err, graph_store.ErrNilContext) {
		t.Fatal(err)
	}
}
