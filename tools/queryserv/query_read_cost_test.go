package queryserv

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

type catalogCountingReader struct {
	*graph_memory.Graph
	queries        int
	nodeErr        error
	catalogErr     error
	catalogErrorAt int
	referencesErr  error
}

// QueryNodesContext exposes accidental catalog scans in exact-identity queries.
func (reader *catalogCountingReader) QueryNodesContext(ctx context.Context, query graph_store.NodeQuery) ([]*basetypes.Node, error) {
	reader.queries++
	if reader.catalogErr != nil && (reader.catalogErrorAt == 0 || reader.queries == reader.catalogErrorAt) {
		return nil, reader.catalogErr
	}
	return reader.Graph.QueryNodesContext(ctx, query)
}

// GetNodesByIDsContext preserves errors while materializing explicit route references.
func (reader *catalogCountingReader) GetNodesByIDsContext(ctx context.Context, ids []string) (map[string]*basetypes.Node, error) {
	if reader.referencesErr != nil {
		return nil, reader.referencesErr
	}
	return reader.Graph.GetNodesByIDsContext(ctx, ids)
}

// GetNodeContext preserves explicit backend failures for the primary-key path.
func (reader *catalogCountingReader) GetNodeContext(ctx context.Context, id string) (*basetypes.Node, error) {
	if reader.nodeErr != nil {
		return nil, reader.nodeErr
	}
	return reader.Graph.GetNodeContext(ctx, id)
}

// TestExactNodeSearchAvoidsCatalog checks identity, scope, missing nodes and read failures.
func TestExactNodeSearchAvoidsCatalog(t *testing.T) {
	readFailure := errors.New("primary key read failed")
	for _, test := range []struct {
		name    string
		missing bool
		filter  toolscontract.ScopeFilter
		readErr error
		wantErr error
	}{
		{name: "exact"},
		{name: "missing", missing: true, wantErr: toolscontract.ErrNodeNotFound},
		{name: "scope", filter: toolscontract.ScopeFilter{WorkspaceID: "other"}, wantErr: toolscontract.ErrNodeNotFound},
		{name: "backend error", readErr: readFailure, wantErr: readFailure},
	} {
		t.Run(test.name, func(t *testing.T) {
			node := &basetypes.Node{Kind: basetypes.KindFunction, Name: "Run", QualName: "pkg.Run", FilePath: "main.go", StartLine: 3, EndLine: 8}
			node.InitNodeID()
			reader := &catalogCountingReader{Graph: graph_memory.New(), nodeErr: test.readErr, catalogErr: errors.New("unexpected catalog scan")}
			if !test.missing {
				require.NoError(t, reader.AddBatchContext(t.Context(), []*basetypes.Node{node}, nil))
			}
			service, err := NewService(reader)
			require.NoError(t, err)
			t.Cleanup(func() { require.NoError(t, service.CloseSourceOperations()) })
			got, err := service.resolveNodeSearch(t.Context(), node.ID, test.filter)
			if test.wantErr != nil {
				require.ErrorIs(t, err, test.wantErr)
			} else {
				require.NoError(t, err)
				require.Equal(t, node, got)
			}
			require.Zero(t, reader.queries)
		})
	}
}

// TestTextNodeSearchRetainsCandidateResolution protects ambiguous name handling.
func TestTextNodeSearchRetainsCandidateResolution(t *testing.T) {
	reader := &catalogCountingReader{Graph: graph_memory.New()}
	first := &basetypes.Node{Kind: basetypes.KindFunction, Name: "Run", QualName: "pkg.Run", FilePath: "one.go", StartLine: 1}
	second := &basetypes.Node{Kind: basetypes.KindFunction, Name: "Run", QualName: "other.Run", FilePath: "two.go", StartLine: 1}
	first.InitNodeID()
	second.InitNodeID()
	require.NoError(t, reader.AddBatchContext(t.Context(), []*basetypes.Node{first, second}, nil))
	service, err := NewService(reader)
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, service.CloseSourceOperations()) })
	got, err := service.resolveNodeSearch(t.Context(), "pkg.Run", toolscontract.ScopeFilter{})
	require.NoError(t, err)
	require.Equal(t, first.ID, got.ID)
	_, err = service.resolveNodeSearch(t.Context(), "Run", toolscontract.ScopeFilter{})
	require.ErrorIs(t, err, toolscontract.ErrNodeNotFound)
	require.Positive(t, reader.queries)
}
