package graph_memory

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

func TestProjectionRevisionTracksEvidenceChanges(t *testing.T) {
	ctx := context.Background()
	store := New()
	edge := &basetypes.Edge{From: "source", To: "target", Kind: basetypes.EdgeCalls}
	require.NoError(t, store.AddEdgeContext(ctx, edge))
	before, err := store.ProjectionRevisionContext(ctx)
	require.NoError(t, err)
	changed, err := store.SetEdgeProvenanceContext(ctx, edge, basetypes.OriginLSPResolved)
	require.NoError(t, err)
	require.True(t, changed)
	afterProvenance, err := store.ProjectionRevisionContext(ctx)
	require.NoError(t, err)
	require.Greater(t, afterProvenance, before)
	edge.Meta = map[string]any{"reason": "updated"}
	require.NoError(t, store.PersistEdgeAttributesContext(ctx, edge))
	afterEvidence, err := store.ProjectionRevisionContext(ctx)
	require.NoError(t, err)
	require.Greater(t, afterEvidence, afterProvenance)
}
func TestProjectionRevisionTracksImportBindingChanges(t *testing.T) {
	ctx := context.Background()
	store := New()
	codeScope := testImportScope("revision", ".")
	before, err := store.ProjectionRevisionContext(ctx)
	require.NoError(t, err)
	binding := graph_store.ImportBinding{BindingKind: basetypes.ImportBindingKindNamed,
		Language:    basetypes.LanguageGo,
		WorkspaceID: codeScope.WorkspaceID, ScopeID: codeScope.ScopeID, RepoPrefix: codeScope.RepoPrefix,
		ProjectID: codeScope.ProjectID, FilePath: "main.go", ImportPath: "example/pkg", LocalName: "pkg", ImportedName: "Run",
	}
	bindings := completeTestImportBindings([]graph_store.ImportBinding{binding})
	binding = bindings[0]
	require.NoError(t, store.ReplaceImportBindingsInScopeContext(ctx, codeScope, "main.go", bindings))
	afterReplace, err := store.ProjectionRevisionContext(ctx)
	require.NoError(t, err)
	require.Greater(t, afterReplace, before)
	require.NoError(t, store.UpsertImportBindingsInScopeContext(ctx, []graph_store.ImportBinding{binding}))
	afterUpsert, err := store.ProjectionRevisionContext(ctx)
	require.NoError(t, err)
	require.Greater(t, afterUpsert, afterReplace)
	require.NoError(t, store.DeleteImportBindingsInScopeContext(ctx, codeScope, "main.go"))
	afterDelete, err := store.ProjectionRevisionContext(ctx)
	require.NoError(t, err)
	require.Greater(t, afterDelete, afterUpsert)
}

// TestProjectionRevisionTracksConstantValueChanges invalidates cached interpretations for sidecar writes.
func TestProjectionRevisionTracksConstantValueChanges(t *testing.T) {
	ctx := context.Background()
	store := New()
	scopeID := registerMemoryTestScope(t, store, "constant-revision")
	registered, found, err := store.GetScopeContext(ctx, scopeID)
	require.NoError(t, err)
	require.True(t, found)
	node := &basetypes.Node{Kind: basetypes.KindConstant, Name: "Value", FilePath: "main.go", ScopeID: scopeID, WorkspaceID: registered.WorkspaceID, RepoPrefix: registered.RepoPrefix, ProjectID: registered.ProjectID}
	node.InitNodeID()
	require.NoError(t, store.AddNodeContext(ctx, node))

	before, err := store.ProjectionRevisionContext(ctx)
	require.NoError(t, err)
	row := graph_store.ConstantValueRow{NodeID: node.ID, FilePath: "main.go", Value: "before"}
	require.NoError(t, store.ReplaceConstantValuesContext(ctx, scopeID, "main.go", []graph_store.ConstantValueRow{row}))
	afterInsert, err := store.ProjectionRevisionContext(ctx)
	require.NoError(t, err)
	require.Greater(t, afterInsert, before)

	row.Value = "after"
	require.NoError(t, store.ReplaceConstantValuesContext(ctx, scopeID, "main.go", []graph_store.ConstantValueRow{row}))
	afterUpdate, err := store.ProjectionRevisionContext(ctx)
	require.NoError(t, err)
	require.Greater(t, afterUpdate, afterInsert)

	require.NoError(t, store.ReplaceConstantValuesContext(ctx, scopeID, "main.go", nil))
	afterDelete, err := store.ProjectionRevisionContext(ctx)
	require.NoError(t, err)
	require.Greater(t, afterDelete, afterUpdate)
}
