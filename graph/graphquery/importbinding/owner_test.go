package importbinding_test

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_sqlite"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/graphquery/importbinding"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
)

type ownerQueryStore interface {
	graph_store.ContextNodeQueryReader
	AddBatchContext(context.Context, []*basetypes.Node, []*basetypes.Edge) error
}

type nodeQueryReaderFunc func(context.Context, graph_store.NodeQuery) ([]*basetypes.Node, error)

func (fn nodeQueryReaderFunc) QueryNodesContext(ctx context.Context, query graph_store.NodeQuery) ([]*basetypes.Node, error) {
	return fn(ctx, query)
}

func TestOwnerQueriesBackendParity(t *testing.T) {
	tests := []struct {
		name string
		open func(*testing.T) ownerQueryStore
	}{
		{name: "memory", open: func(*testing.T) ownerQueryStore { return graph_memory.New() }},
		{name: "sqlite", open: func(t *testing.T) ownerQueryStore {
			store, err := graph_sqlite.Open(filepath.Join(t.TempDir(), "graph.sqlite"))
			require.NoError(t, err)
			t.Cleanup(func() { require.NoError(t, store.Close()) })
			return store
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := t.Context()
			store := tt.open(t)
			codeScope := mustCodeScope(t, "project")
			otherScope := mustCodeScope(t, "other")
			nodes := []*basetypes.Node{
				ownerNode(basetypes.KindFile, "src/main.go", "source", codeScope),
				ownerNode(basetypes.KindFile, "src/a.go", "shared", codeScope),
				ownerNode(basetypes.KindFile, "src/b.go", "shared", codeScope),
				ownerNode(basetypes.KindPackage, "pkg", "shared", codeScope),
				ownerNode(basetypes.KindModule, "module", "shared", codeScope),
				ownerNode(basetypes.KindPackage, "pkg-only", "package-unit", codeScope),
				ownerNode(basetypes.KindModule, "module-only", "package-unit", codeScope),
				ownerNode(basetypes.KindFile, "src/main.go", "source", otherScope),
			}
			require.NoError(t, store.AddBatchContext(ctx, nodes, nil))

			sources, err := importbinding.FindSourceOwners(ctx, store, codeScope, []string{"missing.go", `src\main.go`, "src/main.go"})
			require.NoError(t, err)
			require.Len(t, sources, 2)
			require.Equal(t, importbinding.OwnerMissing, sources[0].State)
			require.Equal(t, "missing.go", sources[0].Key)
			require.Equal(t, importbinding.OwnerResolved, sources[1].State)
			require.Equal(t, nodes[0].ID, sources[1].Owner.ID)

			owners, err := importbinding.FindCanonicalOwners(ctx, store, codeScope, []string{"shared", "missing", "package-unit"})
			require.NoError(t, err)
			require.Len(t, owners, 3)
			require.Equal(t, "missing", owners[0].Key)
			require.Equal(t, importbinding.OwnerMissing, owners[0].State)
			require.Equal(t, "package-unit", owners[1].Key)
			require.Equal(t, importbinding.OwnerResolved, owners[1].State)
			require.Equal(t, basetypes.KindPackage, owners[1].Owner.Kind)
			require.Equal(t, "shared", owners[2].Key)
			require.Equal(t, importbinding.OwnerAmbiguous, owners[2].State)
			require.Equal(t, []string{nodes[1].ID, nodes[2].ID}, []string{owners[2].Candidates[0].ID, owners[2].Candidates[1].ID})
		})
	}
}

func TestGroupBindingsBySite(t *testing.T) {
	base := graph_store.ImportBinding{WorkspaceID: "w", RepoPrefix: "r", ProjectID: "p", ScopeID: "s", FilePath: `src\main.ts`, ImportPath: "pkg", ImportSiteID: "site-1", StartLine: 1}
	second := base
	second.LocalName = "b"
	second.BindingOrdinal = 1
	first := base
	first.LocalName = "a"
	otherSite := base
	otherSite.ImportSiteID = "site-2"
	otherSite.StartLine = 2

	groups, err := importbinding.GroupBindingsBySite([]graph_store.ImportBinding{otherSite, second, first})
	require.NoError(t, err)
	require.Len(t, groups, 2)
	require.Equal(t, "site-1", groups[0].ImportSiteID)
	first.FilePath = "src/main.ts"
	second.FilePath = "src/main.ts"
	require.Equal(t, []graph_store.ImportBinding{first, second}, groups[0].Bindings)
	require.Equal(t, "site-2", groups[1].ImportSiteID)
}

func TestGroupBindingsBySiteRejectsMissingIdentity(t *testing.T) {
	_, err := importbinding.GroupBindingsBySite([]graph_store.ImportBinding{{FilePath: "main.go", ImportPath: "pkg"}})
	require.EqualError(t, err, "group import bindings: import site ID is required for main.go")
}

func TestOwnerQueriesRejectInvalidScope(t *testing.T) {
	tests := []struct {
		name string
		run  func(scope.CodeScope) error
	}{
		{name: "source", run: func(codeScope scope.CodeScope) error {
			_, err := importbinding.FindSourceOwners(t.Context(), graph_memory.New(), codeScope, []string{"main.go"})
			return err
		}},
		{name: "canonical", run: func(codeScope scope.CodeScope) error {
			_, err := importbinding.FindCanonicalOwners(t.Context(), graph_memory.New(), codeScope, []string{"unit"})
			return err
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.run(scope.CodeScope{WorkspaceID: "w", RepoPrefix: "r", ProjectID: "p", ScopeID: "wrong"})
			require.ErrorContains(t, err, "does not match identity tuple")
		})
	}
}

func TestOwnerQueriesPropagateReaderErrors(t *testing.T) {
	want := errors.New("query failed")
	reader := nodeQueryReaderFunc(func(context.Context, graph_store.NodeQuery) ([]*basetypes.Node, error) { return nil, want })
	codeScope := mustCodeScope(t, "project")
	_, sourceErr := importbinding.FindSourceOwners(t.Context(), reader, codeScope, []string{"main.go"})
	_, canonicalErr := importbinding.FindCanonicalOwners(t.Context(), reader, codeScope, []string{"unit"})
	require.ErrorIs(t, sourceErr, want)
	require.ErrorIs(t, canonicalErr, want)
}

func TestFindSourceOwnersReportsAmbiguityDeterministically(t *testing.T) {
	codeScope := mustCodeScope(t, "project")
	reader := nodeQueryReaderFunc(func(context.Context, graph_store.NodeQuery) ([]*basetypes.Node, error) {
		return []*basetypes.Node{{ID: "b", Kind: basetypes.KindFile, FilePath: "main.go"}, {ID: "a", Kind: basetypes.KindFile, FilePath: "main.go"}}, nil
	})
	owners, err := importbinding.FindSourceOwners(t.Context(), reader, codeScope, []string{"main.go"})
	require.NoError(t, err)
	require.Equal(t, importbinding.OwnerAmbiguous, owners[0].State)
	require.Nil(t, owners[0].Owner)
	require.Equal(t, []string{"a", "b"}, []string{owners[0].Candidates[0].ID, owners[0].Candidates[1].ID})
}

func TestGroupBindingsBySiteSeparatesProjectionKeys(t *testing.T) {
	bindings := []graph_store.ImportBinding{
		{WorkspaceID: "w", RepoPrefix: "r", ProjectID: "p", ScopeID: "scope-b", FilePath: "main.ts", ImportSiteID: "site", ImportPath: "pkg"},
		{WorkspaceID: "w", RepoPrefix: "r", ProjectID: "p", ScopeID: "scope-a", FilePath: "main.ts", ImportSiteID: "site", ImportPath: "other"},
		{WorkspaceID: "w", RepoPrefix: "r", ProjectID: "p", ScopeID: "scope-a", FilePath: "main.ts", ImportSiteID: "site", ImportPath: "pkg"},
	}
	groups, err := importbinding.GroupBindingsBySite(bindings)
	require.NoError(t, err)
	keys := make([]string, 0, len(groups))
	for _, group := range groups {
		keys = append(keys, group.ScopeID+":"+group.ImportPath)
	}
	require.Equal(t, []string{"scope-a:other", "scope-a:pkg", "scope-b:pkg"}, keys)
	require.NotEqual(t, groups[0].Identity, groups[1].Identity)
	require.NotEqual(t, groups[1].Identity, groups[2].Identity)
}

func mustCodeScope(t *testing.T, project string) scope.CodeScope {
	t.Helper()
	scopeID, err := scope.BuildScopeID("w", "r", project)
	require.NoError(t, err)
	return scope.CodeScope{WorkspaceID: "w", RepoPrefix: "r", ProjectID: project, ScopeID: scopeID}
}

func ownerNode(kind basetypes.NodeKind, filePath, unitID string, codeScope scope.CodeScope) *basetypes.Node {
	node := &basetypes.Node{Kind: kind, Name: filePath, FilePath: filePath, UnitID: unitID, WorkspaceID: codeScope.WorkspaceID, RepoPrefix: codeScope.RepoPrefix, ProjectID: codeScope.ProjectID, ScopeID: codeScope.ScopeID}
	node.InitNodeID()
	return node
}
