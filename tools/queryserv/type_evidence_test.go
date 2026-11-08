package queryserv

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/graphquery"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

// TestQueryNodeTypeEvidenceRoles compares every supported node role with the canonical slot operation.
func TestQueryNodeTypeEvidenceRoles(t *testing.T) {
	for _, tc := range []struct {
		name string
		kind basetypes.NodeKind
		role basetypes.TypeCandidateRole
	}{
		{name: "value", kind: basetypes.KindLocal, role: basetypes.TypeCandidateValue},
		{name: "parameter", kind: basetypes.KindParam, role: basetypes.TypeCandidateParameter},
		{name: "function", kind: basetypes.KindFunction, role: basetypes.TypeCandidateReturn},
		{name: "method", kind: basetypes.KindMethod, role: basetypes.TypeCandidateReturn},
		{name: "closure", kind: basetypes.KindClosure, role: basetypes.TypeCandidateReturn},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store := graph_memory.New()
			require.NoError(t, store.AddBatchContext(t.Context(), []*basetypes.Node{
				{ID: "source", Kind: tc.kind, Language: basetypes.LanguagePython},
				{ID: "target", Kind: basetypes.KindType, Name: "Service", Language: basetypes.LanguagePython},
			}, []*basetypes.Edge{{From: "source", To: "target", Kind: basetypes.EdgeTypeCandidate, Origin: basetypes.OriginASTResolved,
				Meta: map[string]any{basetypes.MetaTypeCandidateRole: string(tc.role), basetypes.MetaTypeEvidence: string(basetypes.TypeEvidenceInferred), basetypes.MetaTypeEvidenceSource: basetypes.TypeEvidenceSourceConstructorDataflow}}}))
			service := &Service{store: store, persistedStore: store}
			want, err := service.ResolveTypeEvidence(t.Context(), toolscontract.TypeResolutionRequest{SourceID: "source", Role: tc.role})
			require.NoError(t, err)
			got, err := service.QueryNodeTypeEvidence(t.Context(), toolscontract.NodeTypeEvidenceRequest{SourceID: "source"})
			require.NoError(t, err)
			require.NotEmpty(t, got.SnapshotIdentity)
			require.Equal(t, []toolscontract.TypeEvidenceView{{Role: tc.role, Result: want}}, got.Views)
			declared, err := service.QueryNodeTypeEvidence(t.Context(), toolscontract.NodeTypeEvidenceRequest{SourceID: "source", Mode: toolscontract.TypeEvidenceQueryDeclared})
			require.NoError(t, err)
			require.Empty(t, declared.Views)
		})
	}
}

// TestQueryNodeTypeEvidenceReturnDiagnostics retains ordered declaration-only and capacity-only slots.
func TestQueryNodeTypeEvidenceReturnDiagnostics(t *testing.T) {
	store := graph_memory.New()
	slot := basetypes.TypeSlotFact{Role: basetypes.TypeCandidateReturn, ReturnPosition: 2, Raw: "Service | None", Annotation: basetypes.TypeAnnotationExplicit,
		Shape: basetypes.DeclaredTypeShapeUnion, Evidence: basetypes.TypeEvidence{Level: basetypes.TypeEvidenceDeclared, Source: basetypes.TypeEvidenceSourceASTAnnotation}, Reason: basetypes.TypeDecisionCompositeType}
	capacity := basetypes.TypeCandidateCapacityFact{Provider: "lsp", Role: basetypes.TypeCandidateReturn, ReturnPosition: 3, OriginalCount: 9, RetainedCount: 8, Overflowed: true}
	require.NoError(t, store.AddNodeContext(t.Context(), &basetypes.Node{ID: "source", Kind: basetypes.KindFunction, Language: basetypes.LanguageGo,
		Meta: map[string]any{basetypes.MetaTypeSlots: []basetypes.TypeSlotFact{slot}, basetypes.MetaTypeCandidateCapacity: []basetypes.TypeCandidateCapacityFact{capacity}}}))
	service := &Service{store: store, persistedStore: store}
	got, err := service.QueryNodeTypeEvidence(t.Context(), toolscontract.NodeTypeEvidenceRequest{SourceID: "source"})
	require.NoError(t, err)
	require.Len(t, got.Views, 2)
	require.Equal(t, []basetypes.TypeSlotFact{slot}, got.Views[0].Result.Slots)
	require.Equal(t, 2, got.Views[0].ReturnPosition)
	require.Equal(t, []basetypes.TypeCandidateCapacityFact{capacity}, got.Views[1].Result.Capacity)
	require.Equal(t, 3, got.Views[1].ReturnPosition)
	got.Views[0].Result.Slots[0].Raw = "mutated"
	got.Views[1].Result.Capacity[0].Provider = "mutated"
	fresh, err := service.QueryNodeTypeEvidence(t.Context(), toolscontract.NodeTypeEvidenceRequest{SourceID: "source"})
	require.NoError(t, err)
	require.Equal(t, slot, fresh.Views[0].Result.Slots[0])
	require.Equal(t, capacity, fresh.Views[1].Result.Capacity[0])
}

type typeEvidenceFaultReader struct {
	graph_store.ContextReader
	nodeErr error
	edgeErr error
}

// GetNodeContext preserves injected node failures through the public operation.
func (r typeEvidenceFaultReader) GetNodeContext(ctx context.Context, id string) (*basetypes.Node, error) {
	if r.nodeErr != nil {
		return nil, r.nodeErr
	}
	return r.ContextReader.GetNodeContext(ctx, id)
}

// GetOutEdgesContext preserves injected adjacency failures during role discovery and resolution.
func (r typeEvidenceFaultReader) GetOutEdgesContext(ctx context.Context, id string) ([]*basetypes.Edge, error) {
	if r.edgeErr != nil {
		return nil, r.edgeErr
	}
	return r.ContextReader.GetOutEdgesContext(ctx, id)
}

// TestQueryNodeTypeEvidenceFailures distinguishes empty evidence from invalid or failed queries.
func TestQueryNodeTypeEvidenceFailures(t *testing.T) {
	store := graph_memory.New()
	require.NoError(t, store.AddNodeContext(t.Context(), &basetypes.Node{ID: "source", Kind: basetypes.KindFunction, Language: basetypes.LanguageGo}))
	service := &Service{store: store, persistedStore: store}
	for _, tc := range []struct {
		name string
		req  toolscontract.NodeTypeEvidenceRequest
		want error
	}{
		{name: "empty", want: toolscontract.ErrEmptyQuery},
		{name: "missing", req: toolscontract.NodeTypeEvidenceRequest{SourceID: "missing"}, want: toolscontract.ErrNodeNotFound},
		{name: "stale", req: toolscontract.NodeTypeEvidenceRequest{SourceID: "source", ExpectedSnapshotIdentity: "old"}, want: toolscontract.ErrRevisionMismatch},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := service.QueryNodeTypeEvidence(t.Context(), tc.req)
			require.ErrorIs(t, err, tc.want)
			require.Equal(t, toolscontract.NodeTypeEvidenceResult{}, got)
		})
	}
	_, err := service.QueryNodeTypeEvidence(t.Context(), toolscontract.NodeTypeEvidenceRequest{SourceID: "source", Mode: "invalid"})
	require.Error(t, err)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, err = service.QueryNodeTypeEvidence(ctx, toolscontract.NodeTypeEvidenceRequest{SourceID: "source"})
	require.ErrorIs(t, err, context.Canceled)
	want := errors.New("type facts unavailable")
	for _, reader := range []typeEvidenceFaultReader{{ContextReader: store, nodeErr: want}, {ContextReader: store, edgeErr: want}} {
		service.store = reader
		got, err := service.QueryNodeTypeEvidence(t.Context(), toolscontract.NodeTypeEvidenceRequest{SourceID: "source"})
		require.ErrorIs(t, err, want)
		require.Equal(t, toolscontract.NodeTypeEvidenceResult{}, got)
	}
	service.store = store
	empty, err := service.QueryNodeTypeEvidence(t.Context(), toolscontract.NodeTypeEvidenceRequest{SourceID: "source"})
	require.NoError(t, err)
	require.True(t, reflect.DeepEqual(empty.Views, []toolscontract.TypeEvidenceView{}))
}

// TestQueryNodeTypeEvidenceUsesOverlay rejects stale identities and keeps overlay-only type candidates.
func TestQueryNodeTypeEvidenceUsesOverlay(t *testing.T) {
	store := graph_memory.New()
	require.NoError(t, store.AddNodeContext(t.Context(), &basetypes.Node{ID: "source", Kind: basetypes.KindLocal, Language: basetypes.LanguagePython}))
	revision, err := graph_store.CurrentAnalysisRevision(t.Context(), store)
	require.NoError(t, err)
	service, err := NewSnapshotService(t.Context(), SnapshotConfig{Reader: store, Facts: &graphquery.EnrichedFactSet{Revision: revision.CacheKey(),
		Nodes: []*basetypes.Node{{ID: "target", Kind: basetypes.KindType, Name: "Service", Language: basetypes.LanguagePython}},
		Edges: []*basetypes.Edge{{From: "source", To: "target", Kind: basetypes.EdgeTypeCandidate, Origin: basetypes.OriginASTResolved,
			Meta: map[string]any{basetypes.MetaTypeEvidence: string(basetypes.TypeEvidenceInferred), basetypes.MetaTypeEvidenceSource: basetypes.TypeEvidenceSourceConstructorDataflow}}},
	}})
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, service.CloseSourceOperations()) })
	got, err := service.QueryNodeTypeEvidence(t.Context(), toolscontract.NodeTypeEvidenceRequest{SourceID: "source"})
	require.NoError(t, err)
	require.Len(t, got.Views, 1)
	require.Equal(t, "target", got.Views[0].Result.Effective[0].Target.ID)
	base, err := graph_store.CurrentSnapshotIdentity(t.Context(), store)
	require.NoError(t, err)
	require.NotEqual(t, base, got.SnapshotIdentity)
	_, err = service.QueryNodeTypeEvidence(t.Context(), toolscontract.NodeTypeEvidenceRequest{SourceID: "source", ExpectedSnapshotIdentity: base})
	require.ErrorIs(t, err, toolscontract.ErrRevisionMismatch)
}
