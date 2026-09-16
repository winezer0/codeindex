package incremental

import (
	"testing"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/scope"
)

// TestDependencyQueriesRejectNilContext verifies cancellation contract at the package boundary.
func TestDependencyQueriesRejectNilContext(t *testing.T) {
	if _, err := PackageNodes(nil, nil, graph_store.NodeQuery{}); err != graph_store.ErrNilContext {
		t.Fatalf("PackageNodes error = %v, want ErrNilContext", err)
	}
	if _, err := UnitFiles(nil, nil); err != graph_store.ErrNilContext {
		t.Fatalf("UnitFiles error = %v, want ErrNilContext", err)
	}
	if _, err := ListScopes(nil, nil, scope.ScopeFilter{}, nil); err != graph_store.ErrNilContext {
		t.Fatalf("ListScopes error = %v, want ErrNilContext", err)
	}
}
