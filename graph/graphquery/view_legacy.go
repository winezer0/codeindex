package graphquery

import (
	"context"

	"github.com/winezer0/codeindex/graph/graph_store"
	"github.com/winezer0/parser/basetypes"
)

// NewGraphView creates a read-only query view over the deprecated Reader API.
// The Reader is immediately wrapped in a context-shaped compatibility adapter
// and is not retained by GraphView itself.
//
// Deprecated: use NewContextGraphView with ContextQueryReader.
func NewGraphView(reader graph_store.Reader, projectors ...Projector) *GraphView {
	return &GraphView{contextReader: newLegacyContextReader(reader), projectors: projectors}
}

type legacyContextReader struct {
	reader graph_store.Reader
}

func (r *legacyContextReader) legacySeedResolver() *SeedResolver {
	return NewSeedResolver(r.reader)
}

var _ graph_store.ContextQueryReader = (*legacyContextReader)(nil)

func newLegacyContextReader(reader graph_store.Reader) graph_store.ContextQueryReader {
	if reader == nil {
		return nil
	}
	return &legacyContextReader{reader: reader}
}

func (r *legacyContextReader) GetNodeContext(ctx context.Context, id string) (*basetypes.Node, error) {
	if err := contextError(ctx); err != nil {
		return nil, err
	}
	return r.reader.GetNode(id), nil
}

func (r *legacyContextReader) GetNodesByIDsContext(ctx context.Context, ids []string) (map[string]*basetypes.Node, error) {
	if err := contextError(ctx); err != nil {
		return nil, err
	}
	return r.reader.GetNodesByIDs(ids), nil
}

func (r *legacyContextReader) GetOutEdgesContext(ctx context.Context, nodeID string) ([]*basetypes.Edge, error) {
	if err := contextError(ctx); err != nil {
		return nil, err
	}
	return r.reader.GetOutEdges(nodeID), nil
}

func (r *legacyContextReader) GetInEdgesContext(ctx context.Context, nodeID string) ([]*basetypes.Edge, error) {
	if err := contextError(ctx); err != nil {
		return nil, err
	}
	return r.reader.GetInEdges(nodeID), nil
}

func (r *legacyContextReader) GetOutEdgesByNodeIDsContext(ctx context.Context, ids []string) (map[string][]*basetypes.Edge, error) {
	if err := contextError(ctx); err != nil {
		return nil, err
	}
	return r.reader.GetOutEdgesByNodeIDs(ids), nil
}

func (r *legacyContextReader) GetInEdgesByNodeIDsContext(ctx context.Context, ids []string) (map[string][]*basetypes.Edge, error) {
	if err := contextError(ctx); err != nil {
		return nil, err
	}
	return r.reader.GetInEdgesByNodeIDs(ids), nil
}

func (r *legacyContextReader) AllNodesContext(ctx context.Context) ([]*basetypes.Node, error) {
	if err := contextError(ctx); err != nil {
		return nil, err
	}
	return r.reader.AllNodes(), nil
}

func (r *legacyContextReader) AllEdgesContext(ctx context.Context) ([]*basetypes.Edge, error) {
	if err := contextError(ctx); err != nil {
		return nil, err
	}
	return r.reader.AllEdges(), nil
}

// ListImportBindings preserves the optional seed-resolution capability for
// legacy readers that expose import bindings.
func (r *legacyContextReader) ListImportBindings(repoPrefix, projectID, filePath string) ([]graph_store.ImportBinding, error) {
	if bindingReader, ok := r.reader.(graph_store.ImportBindingReader); ok {
		return bindingReader.ListImportBindings(repoPrefix, projectID, filePath)
	}
	return nil, nil
}
