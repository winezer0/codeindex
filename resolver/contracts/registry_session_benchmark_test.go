package contracts

import (
	"context"
	"fmt"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_memory"
	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/codeindex/separser/contractmodel"
	"github.com/winezer0/parser/basetypes"
)

// prepareRegistrySeparateSessions preserves the prior snapshot boundaries as a benchmark control.
func prepareRegistrySeparateSessions(ctx context.Context, g graph_store.ContextGraphWriter, opts Options) (*contractmodel.Registry, wrapperGraphInputs, error) {
	var reg *contractmodel.Registry
	var inputs wrapperGraphInputs
	err := withContractReadSession(ctx, g, func(reader graph_store.ContextReader) error {
		var err error
		reg, err = BuildRegistry(ctx, reader, opts.RepoPrefix)
		return err
	})
	if err != nil || opts.ReadSourceForNode == nil {
		return reg, inputs, err
	}
	err = withContractReadSession(ctx, g, func(reader graph_store.ContextReader) error {
		var err error
		inputs, err = readWrapperGraphInputs(ctx, reader)
		return err
	})
	return reg, inputs, err
}

// BenchmarkContractRegistrySessions isolates one versus two read snapshots over the same synthetic graph.
func BenchmarkContractRegistrySessions(b *testing.B) {
	graph := graph_memory.New()
	const count = 1000
	nodes := make([]*basetypes.Node, count)
	for i := range nodes {
		name := fmt.Sprintf("function%d", i)
		id := basetypes.ToNode{NodeKind: basetypes.KindFunction, Name: name, FilePath: "benchmark.go", StartLine: i + 1,
			Language: basetypes.LanguageGo, IsResolved: true}.ToNodeID()
		nodes[i] = &basetypes.Node{ID: id, Kind: basetypes.KindFunction, Name: name, FilePath: "benchmark.go", StartLine: i + 1,
			Language: basetypes.LanguageGo, Meta: map[string]any{"nested": map[string]any{"tags": []string{"first", "second"}}}}
	}
	edges := make([]*basetypes.Edge, count-1)
	for i := range edges {
		edges[i] = &basetypes.Edge{From: nodes[i].ID, To: nodes[i+1].ID, Kind: basetypes.EdgeCalls,
			Origin: basetypes.OriginASTResolved, SourceFile: "benchmark.go", Line: i + 1}
	}
	if err := graph.AddBatchContext(b.Context(), nodes, edges); err != nil {
		b.Fatal(err)
	}
	opts := Options{ReadSourceForNode: func(*basetypes.Node) ([]byte, bool) { return nil, false }}
	for _, tc := range []struct {
		name    string
		prepare func(context.Context, graph_store.ContextGraphWriter, Options) (*contractmodel.Registry, wrapperGraphInputs, error)
	}{
		{name: "separate", prepare: prepareRegistrySeparateSessions},
		{name: "shared", prepare: prepareContractRegistry},
	} {
		b.Run(tc.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				reg, inputs, err := tc.prepare(b.Context(), graph, opts)
				if err != nil {
					b.Fatal(err)
				}
				if reg == nil || len(inputs.nodes) != count {
					b.Fatal("registry inputs changed")
				}
			}
		})
	}
}
