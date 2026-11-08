package queryserv

import (
	"errors"
	"testing"

	"github.com/winezer0/codeindex/graph/enrichment"
	"github.com/winezer0/codeindex/graph/graphquery"
	"github.com/winezer0/codeindex/tools/toolscontract"
)

// TestNativeEnhancementStoreUsesSharedOwner verifies revision and overlay identity across actual leases.
func TestNativeEnhancementStoreUsesSharedOwner(t *testing.T) {
	source, session, backend := newPublicationTestSource(t)
	store, err := NewEnhancementStore(session, source)
	if err != nil {
		t.Fatal(err)
	}
	before, err := store.CaptureEnhancement(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	identity := publicationTestIdentity(t, session)
	if before.Identity != identity.SnapshotIdentity || before.Revision != identity.AnalysisRevision || before.Facts != nil {
		t.Fatalf("snapshot=%+v query=%+v", before, identity)
	}
	facts := &graphquery.EnrichedFactSet{Revision: before.Revision, GapCodes: []string{"producer-gap"}}
	if err := store.PublishEnhancement(t.Context(), before.Identity, facts); err != nil {
		t.Fatal(err)
	}
	after, err := store.CaptureEnhancement(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if before.Identity == after.Identity || before.Revision != after.Revision || after.Facts.GapCodes[0] != "producer-gap" || backend.closed.Load() != 0 {
		t.Fatalf("before=%+v after=%+v", before, after)
	}
	if err := store.PublishEnhancement(t.Context(), before.Identity, facts); !errors.Is(err, toolscontract.ErrRevisionMismatch) {
		t.Fatalf("stale publication=%v", err)
	}
	if _, err := store.ResolveFullValueFlowCandidates(t.Context(), []string{"missing"}, enrichment.FullValueFlowBudget{}); err != nil {
		t.Fatal(err)
	}
	if _, err := NewEnhancementStore(nil, source); err == nil {
		t.Fatal("nil session accepted")
	}
	if _, err := NewEnhancementStore(session, nil); err == nil {
		t.Fatal("nil source accepted")
	}
	if err := session.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := store.CaptureEnhancement(t.Context()); !errors.Is(err, ErrSessionClosed) {
		t.Fatalf("closed source=%v", err)
	}
	if _, err := store.ResolveFullValueFlowCandidates(t.Context(), nil, enrichment.FullValueFlowBudget{}); !errors.Is(err, ErrSessionClosed) {
		t.Fatalf("closed discovery=%v", err)
	}
}
