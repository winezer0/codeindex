package queryserv

import (
	"context"
	"errors"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/graph/graphquery"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"
)

// TestNewSnapshotServiceChecksLeaseIdentity covers construction failures and resource ownership.
func TestNewSnapshotServiceChecksLeaseIdentity(t *testing.T) {
	canceled, cancel := context.WithCancel(t.Context())
	cancel()
	graph := graph_memory.New()
	for _, test := range []struct {
		name   string
		ctx    context.Context
		config SnapshotConfig
		want   error
	}{
		{"nil reader", t.Context(), SnapshotConfig{}, toolscontract.ErrNilStore},
		{"canceled", canceled, SnapshotConfig{Reader: graph}, context.Canceled},
		{"stale overlay", t.Context(), SnapshotConfig{Reader: graph, Facts: &graphquery.EnrichedFactSet{Revision: "stale"}}, toolscontract.ErrRevisionMismatch},
	} {
		t.Run(test.name, func(t *testing.T) {
			if _, err := NewSnapshotService(test.ctx, test.config); !errors.Is(err, test.want) {
				t.Fatalf("error=%v, want %v", err, test.want)
			}
		})
	}
	for _, borrow := range []bool{false, true} {
		runtime := NewSourceOperationRuntime()
		config := SnapshotConfig{Reader: graph}
		if borrow {
			config.Runtime = runtime
		}
		service, err := NewSnapshotService(t.Context(), config)
		if err != nil {
			t.Fatal(err)
		}
		if err := service.CloseSourceOperations(); err != nil {
			t.Fatal(err)
		}
		if borrow && runtime.syntaxClosed {
			t.Fatal("borrowed runtime closed")
		}
		if !borrow && !service.syntaxRuntime.syntaxClosed {
			t.Fatal("owned runtime not closed")
		}
		if err := runtime.CloseSourceOperations(); err != nil {
			t.Fatal(err)
		}
	}
}

// TestSnapshotServiceDetachesFacts prevents caller mutations from changing a leased query view.
func TestSnapshotServiceDetachesFacts(t *testing.T) {
	graph := graph_memory.New()
	revision, err := graph_store.CurrentAnalysisRevision(t.Context(), graph)
	if err != nil {
		t.Fatal(err)
	}
	facts := &graphquery.EnrichedFactSet{Revision: revision.CacheKey(), Nodes: []*basetypes.Node{{ID: "overlay", Name: "original", Kind: basetypes.KindFunction}}}
	service, err := NewSnapshotService(t.Context(), SnapshotConfig{Reader: graph, Facts: facts})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := service.CloseSourceOperations(); err != nil {
			t.Error(err)
		}
	})
	facts.Nodes[0].Name = "changed"
	result, err := service.GetSymbolContext(t.Context(), toolscontract.SymbolContextRequest{ID: "overlay"})
	if err != nil || result.Node.Name != "original" {
		t.Fatalf("result=%+v error=%v", result, err)
	}
}
