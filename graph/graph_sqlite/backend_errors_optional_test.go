package graph_sqlite

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/scope"
	"github.com/winezer0/parser/basetypes"
)

func TestOptionalContextCapabilitiesWrapClosedBackend(t *testing.T) {
	store, err := Open(":memory:")
	require.NoError(t, err)
	require.NoError(t, store.Close())
	ctx := context.Background()
	codeScopeID, err := scope.BuildScopeID("workspace", "repository", ".")
	require.NoError(t, err)
	codeScope := scope.CodeScope{WorkspaceID: "workspace", RepositoryID: "repository", RepoPrefix: "repo", ScopeID: codeScopeID, ProjectID: "."}

	tests := []struct {
		name string
		call func() error
	}{
		{
			name: "node fan counts",
			call: func() error {
				_, err := store.NodeFanCountsContext(ctx, []string{"n"}, nil, nil)
				return err
			},
		},
		{
			name: "dead code candidates",
			call: func() error {
				_, err := store.DeadCodeCandidatesContext(ctx, []basetypes.NodeKind{basetypes.KindFunction}, nil)
				return err
			},
		},
		{
			name: "constant values",
			call: func() error {
				return store.BulkSetConstantValuesContext(ctx, codeScopeID, []graph_store.ConstantValueRow{{NodeID: "n", FilePath: "x.go", Value: "1"}})
			},
		},
		{
			name: "import bindings",
			call: func() error {
				_, _, err := store.FindImportBindingInScopeContext(ctx, codeScope, "main.go", "fmt")
				return err
			},
		},
		{
			name: "repo index state",
			call: func() error {
				_, _, err := store.GetRepoIndexStateContext(ctx, codeScopeID)
				return err
			},
		},
		{
			name: "file mtimes",
			call: func() error {
				_, err := store.FileMtimesContext(ctx, codeScopeID)
				return err
			},
		},
		{
			name: "reference facts",
			call: func() error {
				_, err := store.LoadRefFactsByFilesContext(ctx, codeScopeID, []string{"main.go"})
				return err
			},
		},
		{
			name: "file subgraph",
			call: func() error {
				_, _, err := store.GetFileSubGraphContext(ctx, "main.go")
				return err
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			require.ErrorIs(t, test.call(), graph_store.ErrBackendUnavailable)
		})
	}
}
