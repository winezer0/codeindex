package graph_store_test

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/winezer0/codeindex/analysiscontract"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/resolver/calltarget"
	graphscope "github.com/winezer0/codeindex/scope"
	"github.com/winezer0/codeindex/tools/queryserv"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

// nativeScopedNode builds a scoped declaration through the production identity constructor.
func nativeScopedNode(t *testing.T, name string) *basetypes.Node {
	t.Helper()
	id, err := graphscope.BuildScopeID("audit", "repo", ".")
	if err != nil {
		t.Fatal(err)
	}
	node := &basetypes.Node{Kind: basetypes.KindFunction, Name: name, FilePath: "main.go", Language: basetypes.LanguageGo,
		WorkspaceID: "audit", RepoPrefix: "repo", ProjectID: ".", ScopeID: id, StartLine: 1, EndLine: 2}
	node.InitNodeID()
	return node
}

// nativeTestStore opens either backend with the same current analysis contract.
func nativeTestStore(t *testing.T, backend string) graph_store.Store {
	t.Helper()
	if backend == "memory" {
		return graph_memory.New()
	}
	store, err := graph_sqlite.Open(filepath.Join(t.TempDir(), "index.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := store.Close(); err != nil {
			t.Error(err)
		}
	})
	node := nativeScopedNode(t, "metadata")
	err = store.SetRepoIndexStateContext(t.Context(), graph_store.RepoIndexState{
		ScopeID: node.ScopeID, WorkspaceID: node.WorkspaceID, RepoPrefix: node.RepoPrefix, ProjectID: node.ProjectID,
		AnalysisContractSnapshot: analysiscontract.ContractSnapshot()})
	if err != nil {
		t.Fatal(err)
	}
	return store
}

// TestNewGraphWriterUsesOnlyNativeIdentity checks admission and public lookup across both backends.
func TestNewGraphWriterUsesOnlyNativeIdentity(t *testing.T) {
	for _, backend := range []string{"memory", "sqlite"} {
		t.Run(backend, func(t *testing.T) {
			for _, legacy := range []bool{false, true} {
				name := "native_control"
				if legacy {
					name = "legacy_write"
				}
				t.Run(name, func(t *testing.T) {
					store := nativeTestStore(t, backend)
					node := nativeScopedNode(t, "target")
					if legacy {
						node.ID = node.IdentityTarget().InitToNodeID()
					}
					err := store.AddNodeContext(t.Context(), node)
					if legacy {
						if !errors.Is(err, graph_store.ErrPersistedNodeOpaque) {
							t.Fatalf("legacy admission error=%v", err)
						}
						missing, readErr := graph_store.ReadNodeStrict(t.Context(), store, node.ID)
						if readErr != nil || missing != nil {
							t.Fatalf("rejected node=%+v error=%v", missing, readErr)
						}
						return
					}
					if err != nil {
						t.Fatal(err)
					}
					service, err := queryserv.NewService(store)
					if err != nil {
						t.Fatal(err)
					}
					refs, err := service.LookupNodeRefs(t.Context(), toolscontract.ReferenceScope{}, []string{node.ID})
					if err != nil || len(refs) != 1 || refs[0].Err != nil || refs[0].CanonicalID != node.ID || refs[0].Reference.Value != node.ID {
						t.Fatalf("native lookup=%+v error=%v", refs, err)
					}
				})
			}
		})
	}
}

// TestNativeBatchAdmissionRejectsLegacyAtomically preserves accepted rows on a mixed-format batch failure.
func TestNativeBatchAdmissionRejectsLegacyAtomically(t *testing.T) {
	for _, backend := range []string{"memory", "sqlite"} {
		t.Run(backend, func(t *testing.T) {
			store := nativeTestStore(t, backend)
			existing := nativeScopedNode(t, "existing")
			if err := store.AddNodeContext(t.Context(), existing); err != nil {
				t.Fatal(err)
			}
			accepted, legacy := nativeScopedNode(t, "new"), nativeScopedNode(t, "legacy")
			legacy.ID = legacy.IdentityTarget().InitToNodeID()
			err := store.AddBatchContext(t.Context(), []*basetypes.Node{accepted, legacy}, nil)
			if !errors.Is(err, graph_store.ErrPersistedNodeOpaque) {
				t.Fatalf("mixed batch error=%v", err)
			}
			nodes, err := graph_store.ReadNodesByIDsStrict(t.Context(), store, []string{existing.ID, accepted.ID, legacy.ID})
			if err != nil || nodes[existing.ID] == nil || nodes[existing.ID].ID != existing.ID || nodes[accepted.ID] != nil || nodes[legacy.ID] != nil {
				t.Fatalf("mixed batch changed accepted rows: %+v error=%v", nodes, err)
			}
		})
	}
}

// TestNativeConfirmedEdgeCleanupThroughResolver checks final persisted metadata on both backends.
func TestNativeConfirmedEdgeCleanupThroughResolver(t *testing.T) {
	for _, backend := range []string{"memory", "sqlite"} {
		t.Run(backend, func(t *testing.T) {
			store := nativeTestStore(t, backend)
			caller, target := nativeScopedNode(t, "caller"), nativeScopedNode(t, "callee")
			edge := &basetypes.Edge{From: caller.ID, To: target.ID, Kind: basetypes.EdgeCalls, SourceFile: "main.go", Line: 1,
				Origin: basetypes.OriginLSPResolved, ResolutionState: basetypes.ResolutionResolved,
				Meta: map[string]any{basetypes.MetaResolverReason: basetypes.ResolverReasonAmbiguousFallback,
					basetypes.MetaCandidateCount: 1, basetypes.MetaCandidateEvidence: []basetypes.CandidateEvidence{{CandidateID: target.ID}}}}
			if err := store.AddBatchContext(t.Context(), []*basetypes.Node{caller, target}, []*basetypes.Edge{edge}); err != nil {
				t.Fatal(err)
			}
			if _, err := calltarget.New(store).ResolveAllResult(t.Context()); err != nil {
				t.Fatal(err)
			}
			edges, err := graph_store.ReadOutEdgesStrict(t.Context(), store, caller.ID)
			if err != nil || len(edges) != 1 {
				t.Fatalf("edges=%+v error=%v", edges, err)
			}
			actual := edges[0]
			if actual.To != target.ID || actual.Origin != basetypes.OriginLSPResolved || actual.ResolutionState != basetypes.ResolutionResolved ||
				basetypes.HasCandidateEvidence(actual) || actual.Meta[basetypes.MetaResolverReason] != nil {
				t.Fatalf("confirmed edge retained stale state: %+v", actual)
			}
		})
	}
}
