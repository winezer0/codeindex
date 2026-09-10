package graph_store_test

import (
	"context"
	"fmt"
	"path/filepath"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/parser/basetypes"
	"github.com/winezer0/parser/memstore"
	"github.com/winezer0/semantic/enrich"
)

type candidateStoreFactory struct {
	name string
	open func(*testing.T) (memstore.ContextStore, func())
}

type backendCandidateFixture struct {
	sourceID       string
	prefix         string
	count          int
	level          basetypes.TypeEvidenceLevel
	evidenceSource string
}

// TestTypeCandidateAdmissionBackendParity verifies incremental eviction on memory and SQLite stores.
func TestTypeCandidateAdmissionBackendParity(t *testing.T) {
	t.Parallel()
	factories := []candidateStoreFactory{
		{name: "memory", open: func(*testing.T) (memstore.ContextStore, func()) {
			return graph_memory.New(), func() {}
		}},
		{name: "sqlite", open: func(t *testing.T) (memstore.ContextStore, func()) {
			store, err := graph_sqlite.Open(filepath.Join(t.TempDir(), "candidate.sqlite"))
			if err != nil {
				t.Fatal(err)
			}
			return store, func() { _ = store.Close() }
		}},
	}
	for _, factory := range factories {
		factory := factory
		t.Run(factory.name, func(t *testing.T) {
			store, closeStore := factory.open(t)
			defer closeStore()
			verifyIncrementalCandidateEviction(t, store)
		})
	}
}

// verifyIncrementalCandidateEviction checks that stronger evidence replaces the weakest persisted candidate.
func verifyIncrementalCandidateEviction(t *testing.T, store memstore.ContextStore) {
	t.Helper()
	ctx := context.Background()
	sourceID := basetypes.ToNode{NodeKind: basetypes.KindVariable, Name: "source", IsResolved: true}.ToNodeID()
	source := &basetypes.Node{ID: sourceID, Kind: basetypes.KindVariable, Name: "source"}
	if err := store.AddNodeContext(ctx, source); err != nil {
		t.Fatal(err)
	}
	weak := makeBackendCandidates(t, store, backendCandidateFixture{sourceID: source.ID, prefix: "Weak", count: basetypes.MaxTypeCandidatesPerProviderSlot, level: basetypes.TypeEvidenceTextual, evidenceSource: "textual"})
	if _, err := enrich.AddTypeCandidates(ctx, store, weak, "provider", basetypes.OriginTextMatched); err != nil {
		t.Fatal(err)
	}
	strong := makeBackendCandidates(t, store, backendCandidateFixture{sourceID: source.ID, prefix: "Strong", count: 1, level: basetypes.TypeEvidenceDeclared, evidenceSource: "ast_annotation"})[0]
	if _, err := enrich.AddTypeCandidate(ctx, store, strong, "provider", basetypes.OriginLSPResolved); err != nil {
		t.Fatal(err)
	}
	edges, err := store.GetOutEdgesContext(ctx, source.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(edges) != basetypes.MaxTypeCandidatesPerProviderSlot {
		t.Fatalf("candidate count = %d, want %d", len(edges), basetypes.MaxTypeCandidatesPerProviderSlot)
	}
	foundStrong := false
	for _, edge := range edges {
		foundStrong = foundStrong || edge.To == strong.TargetID()
	}
	if !foundStrong {
		t.Fatalf("strong candidate %q was not persisted", strong.TargetID())
	}
}

// makeBackendCandidates creates resolved candidates and their target nodes for backend parity tests.
func makeBackendCandidates(t *testing.T, store memstore.ContextStore, fixture backendCandidateFixture) []basetypes.TypeCandidate {
	t.Helper()
	result := make([]basetypes.TypeCandidate, 0, fixture.count)
	for index := 0; index < fixture.count; index++ {
		name := fmt.Sprintf("%s%02d", fixture.prefix, index)
		targetID := basetypes.ToNode{NodeKind: basetypes.KindType, Name: name, IsResolved: true}.ToNodeID()
		target := &basetypes.Node{ID: targetID, Kind: basetypes.KindType, Name: name}
		if err := store.AddNodeContext(context.Background(), target); err != nil {
			t.Fatal(err)
		}
		result = append(result, basetypes.TypeCandidate{
			SourceID: fixture.sourceID, Target: basetypes.ToNode{ID: target.ID, NodeKind: basetypes.KindType, IsResolved: true}, Role: basetypes.TypeCandidateValue,
			Evidence: basetypes.TypeEvidence{Level: fixture.level, Source: fixture.evidenceSource}, Classification: basetypes.TargetClassification{State: basetypes.ResolutionResolved},
		})
	}
	return result
}
