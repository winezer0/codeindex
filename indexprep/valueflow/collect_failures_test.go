package valueflow

import (
	"context"
	"errors"
	"testing"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

type failingCollectionSource struct {
	graph_store.ContextReader
	edges []*basetypes.Edge
	err   error
}

// WithContextReadSession supplies only the reader operations required before a collection failure.
func (source failingCollectionSource) WithContextReadSession(ctx context.Context, fn func(graph_store.ContextReader) error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return fn(source)
}

// EdgesByKindContext exposes a failing backend or corrupt raw facts to the strict reader.
func (source failingCollectionSource) EdgesByKindContext(context.Context, basetypes.EdgeKind) ([]*basetypes.Edge, error) {
	return source.edges, source.err
}

// TestCollectStrictReadFailures keeps backend errors and missing provenance from becoming valid enhancements.
func TestCollectStrictReadFailures(t *testing.T) {
	backendErr := errors.New("collection backend failed")
	for _, test := range []struct {
		name   string
		source failingCollectionSource
		want   error
	}{
		{name: "backend failure", source: failingCollectionSource{err: backendErr}, want: backendErr},
		{name: "missing origin", source: failingCollectionSource{edges: []*basetypes.Edge{
			{From: "input", To: "output", Kind: basetypes.EdgeValueFlow},
		}}, want: graph_store.ErrEdgeOriginMissing},
	} {
		t.Run(test.name, func(t *testing.T) {
			facts, err := Collect(t.Context(), test.source, nil)
			if !errors.Is(err, test.want) || facts != nil {
				t.Fatalf("facts=%+v err=%v want=%v", facts, err, test.want)
			}
		})
	}
}
