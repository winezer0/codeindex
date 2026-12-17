package graph_store

import (
	"context"
	"fmt"
	"iter"
	"sort"

	"github.com/winezer0/parser/basetypes"
)

// These helpers preserve backend errors for callers that use the graph-store
// read surface without depending on a concrete backend.
// ReadNodeStrict preserves backend errors through the minimal node-read contract.
func ReadNodeStrict(ctx context.Context, r ContextNodeReader, id string) (*basetypes.Node, error) {
	return r.GetNodeContext(ctx, id)
}
func ReadNodeByQualNameStrict(ctx context.Context, r ContextReader, name string) (*basetypes.Node, error) {
	return r.GetNodeByQualNameContext(ctx, name)
}
func ReadNodesByNameStrict(ctx context.Context, r ContextReader, name string) ([]*basetypes.Node, error) {
	return r.FindNodesByNameContext(ctx, name)
}
func ReadNodesByQueryStrict(ctx context.Context, r ContextReader, query NodeQuery) ([]*basetypes.Node, error) {
	reader, ok := r.(ContextNodeQueryReader)
	if !ok {
		return nil, ErrContextReaderUnavailable
	}
	return reader.QueryNodesContext(ctx, query)
}
func ReadNodesByQualNamesStrict(ctx context.Context, r ContextReader, names []string) (map[string]*basetypes.Node, error) {
	return r.GetNodesByQualNamesContext(ctx, names)
}
func ReadNodesContainingStrict(ctx context.Context, r ContextReader, name string, limit int) ([]*basetypes.Node, error) {
	return r.FindNodesByNameContainingContext(ctx, name, limit)
}
func ReadNodesByNamesStrict(ctx context.Context, r ContextReader, names []string) (map[string][]*basetypes.Node, error) {
	return r.FindNodesByNamesContext(ctx, names)
}
func ReadFileNodesStrict(ctx context.Context, r ContextReader, path string) ([]*basetypes.Node, error) {
	return r.GetFileNodesContext(ctx, path)
}
func ReadOutEdgesStrict(ctx context.Context, r ContextEdgeReader, id string) ([]*basetypes.Edge, error) {
	values, err := r.GetOutEdgesContext(ctx, id)
	return checkedEdges(values, err)
}
func ReadInEdgesStrict(ctx context.Context, r ContextEdgeReader, id string) ([]*basetypes.Edge, error) {
	values, err := r.GetInEdgesContext(ctx, id)
	return checkedEdges(values, err)
}
func ReadOutEdgesByNodeIDsStrict(ctx context.Context, r ContextEdgeReader, ids []string) (map[string][]*basetypes.Edge, error) {
	values, err := r.GetOutEdgesByNodeIDsContext(ctx, ids)
	return checkedEdgeMap(values, err)
}
func ReadInEdgesByNodeIDsStrict(ctx context.Context, r ContextEdgeReader, ids []string) (map[string][]*basetypes.Edge, error) {
	values, err := r.GetInEdgesByNodeIDsContext(ctx, ids)
	return checkedEdgeMap(values, err)
}

// ContextFactReader reads persisted facts for consumers that build their own indexes.
type ContextFactReader interface {
	ContextSnapshotReader
	NodesByKindContext(context.Context, basetypes.NodeKind) ([]*basetypes.Node, error)
}

// ContextFactSessionProvider supplies one consistent view of persisted facts and optional import bindings.
type ContextFactSessionProvider interface {
	WithContextFactSession(context.Context, func(ContextFactReader) error) error
}

// WithContextFactSession uses the narrowest supported session while preserving backend transactions.
func WithContextFactSession(ctx context.Context, reader ContextFactReader, fn func(ContextFactReader) error) error {
	if ctx == nil {
		return ErrNilContext
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if reader == nil || fn == nil {
		return ErrContextReaderUnavailable
	}
	if provider, ok := reader.(ContextFactSessionProvider); ok {
		return provider.WithContextFactSession(ctx, fn)
	}
	if provider, ok := reader.(ContextReadSessionProvider); ok {
		return provider.WithContextReadSession(ctx, func(snapshot ContextReader) error {
			return fn(snapshot)
		})
	}
	return fn(reader)
}

func ReadAllNodesStrict(ctx context.Context, r ContextSnapshotReader) ([]*basetypes.Node, error) {
	return r.AllNodesContext(ctx)
}

// ReadAllNodesWithoutValueFlowDiagnosticsStrict avoids loading the Value Flow
// diagnostic sidecar when the consumer only needs graph projection fields.
func ReadAllNodesWithoutValueFlowDiagnosticsStrict(ctx context.Context, r ContextSnapshotReader) ([]*basetypes.Node, error) {
	if reader, ok := r.(ContextNodeValueFlowProjectionReader); ok {
		return reader.AllNodesWithoutValueFlowDiagnosticsContext(ctx)
	}
	nodes, err := r.AllNodesContext(ctx)
	if err != nil {
		return nil, err
	}
	return omitValueFlowDiagnostics(nodes), nil
}

// ReadNodesByKindWithoutValueFlowDiagnosticsStrict reads one node kind without
// materializing its Value Flow diagnostic sidecar when the backend supports it.
func ReadNodesByKindWithoutValueFlowDiagnosticsStrict(ctx context.Context, r interface {
	NodesByKindContext(context.Context, basetypes.NodeKind) ([]*basetypes.Node, error)
}, kind basetypes.NodeKind) (iter.Seq[*basetypes.Node], error) {
	var (
		nodes []*basetypes.Node
		err   error
	)
	if reader, ok := r.(ContextNodeValueFlowProjectionReader); ok {
		nodes, err = reader.NodesByKindWithoutValueFlowDiagnosticsContext(ctx, kind)
	} else {
		nodes, err = r.NodesByKindContext(ctx, kind)
		nodes = omitValueFlowDiagnostics(nodes)
	}
	return sliceNodes(nodes), err
}

// ReadNodesByQueryWithoutValueFlowDiagnosticsStrict uses a backend projection
// when available and otherwise removes only the unused sidecar from detached
// result nodes.
func ReadNodesByQueryWithoutValueFlowDiagnosticsStrict(ctx context.Context, r ContextNodeQueryReader, query NodeQuery) ([]*basetypes.Node, error) {
	if reader, ok := r.(ContextNodeValueFlowProjectionReader); ok {
		return reader.QueryNodesWithoutValueFlowDiagnosticsContext(ctx, query)
	}
	nodes, err := r.QueryNodesContext(ctx, query)
	if err != nil {
		return nil, err
	}
	return omitValueFlowDiagnostics(nodes), nil
}

// ReadNodesByIDsWithoutValueFlowDiagnosticsStrict reads referenced nodes
// without loading their Value Flow diagnostic sidecars when supported.
func ReadNodesByIDsWithoutValueFlowDiagnosticsStrict(ctx context.Context, r ContextNodeReader, ids []string) (map[string]*basetypes.Node, error) {
	if reader, ok := r.(ContextNodeValueFlowProjectionReader); ok {
		return reader.GetNodesByIDsWithoutValueFlowDiagnosticsContext(ctx, ids)
	}
	nodes, err := r.GetNodesByIDsContext(ctx, ids)
	if err != nil {
		return nil, err
	}
	projected := make(map[string]*basetypes.Node, len(nodes))
	for id, node := range nodes {
		projected[id] = omitNodeValueFlowDiagnostics(node)
	}
	return projected, nil
}

func omitValueFlowDiagnostics(nodes []*basetypes.Node) []*basetypes.Node {
	if nodes == nil {
		return nil
	}
	projected := make([]*basetypes.Node, len(nodes))
	for i, node := range nodes {
		projected[i] = omitNodeValueFlowDiagnostics(node)
	}
	return projected
}

func omitNodeValueFlowDiagnostics(node *basetypes.Node) *basetypes.Node {
	if node == nil {
		return nil
	}
	copy := *node
	if len(node.Meta) > 0 {
		copy.Meta = make(map[string]any, len(node.Meta))
		for key, value := range node.Meta {
			if key != basetypes.MetaValueFlowDiagnostics {
				copy.Meta[key] = value
			}
		}
		if len(copy.Meta) == 0 {
			copy.Meta = nil
		}
	}
	return &copy
}

func ReadAllEdgesStrict(ctx context.Context, r ContextSnapshotReader) ([]*basetypes.Edge, error) {
	values, err := r.AllEdgesContext(ctx)
	return checkedEdges(values, err)
}
func ReadNodesByKindStrict(ctx context.Context, r interface {
	NodesByKindContext(context.Context, basetypes.NodeKind) ([]*basetypes.Node, error)
}, kind basetypes.NodeKind) (iter.Seq[*basetypes.Node], error) {
	values, err := r.NodesByKindContext(ctx, kind)
	return sliceNodes(values), err
}
func ReadEdgesByKindStrict(ctx context.Context, r interface {
	EdgesByKindContext(context.Context, basetypes.EdgeKind) ([]*basetypes.Edge, error)
}, kind basetypes.EdgeKind) (iter.Seq[*basetypes.Edge], error) {
	values, err := r.EdgesByKindContext(ctx, kind)
	values, err = checkedEdges(values, err)
	return sliceEdges(values), err
}
func ReadEdgesWithUnresolvedTargetStrict(ctx context.Context, r interface {
	EdgesWithUnresolvedTargetContext(context.Context) ([]*basetypes.Edge, error)
}) (iter.Seq[*basetypes.Edge], error) {
	values, err := r.EdgesWithUnresolvedTargetContext(ctx)
	values, err = checkedEdges(values, err)
	return sliceEdges(values), err
}

// BindingOwnerStrict returns the unique structural owner of a binding.
func BindingOwnerStrict(ctx context.Context, r ContextEdgeReader, bindingID string) (string, error) {
	edges, err := ReadOutEdgesStrict(ctx, r, bindingID)
	if err != nil {
		return "", err
	}
	owners := make(map[string]struct{})
	for _, edge := range edges {
		if edge != nil && (edge.Kind == basetypes.EdgeMemberOf || edge.Kind == basetypes.EdgeParamOf) {
			if edge.From != bindingID || edge.To == "" {
				return "", fmt.Errorf("%w: binding=%q from=%q to=%q", ErrInvalidBindingOwnership, bindingID, edge.From, edge.To)
			}
			owners[edge.To] = struct{}{}
		}
	}
	if len(owners) == 0 {
		return "", nil
	}
	values := make([]string, 0, len(owners))
	for owner := range owners {
		values = append(values, owner)
	}
	sort.Strings(values)
	if len(values) > 1 {
		return "", &BindingOwnerConflictError{BindingID: bindingID, Owners: values}
	}
	return values[0], nil
}
func ReadNodesByIDsStrict(ctx context.Context, r ContextReader, ids []string) (map[string]*basetypes.Node, error) {
	return r.GetNodesByIDsContext(ctx, ids)
}
func ReadNodeCountStrict(ctx context.Context, r ContextReader) (int, error) {
	return r.NodeCountContext(ctx)
}
func ReadEdgeCountStrict(ctx context.Context, r ContextReader) (int, error) {
	return r.EdgeCountContext(ctx)
}
func ReadStatsStrict(ctx context.Context, r ContextReader) (GraphStats, error) {
	return r.StatsContext(ctx)
}
func ReadRepoStatsStrict(ctx context.Context, r ContextReader) (map[string]GraphStats, error) {
	return r.RepoStatsContext(ctx)
}
func ReadEdgeIdentityRevisionsStrict(ctx context.Context, r ContextReader) (int, error) {
	return r.EdgeIdentityRevisionsContext(ctx)
}
func sliceNodes(values []*basetypes.Node) iter.Seq[*basetypes.Node] {
	return func(yield func(*basetypes.Node) bool) {
		for _, value := range values {
			if !yield(value) {
				return
			}
		}
	}
}
func sliceEdges(values []*basetypes.Edge) iter.Seq[*basetypes.Edge] {
	return func(yield func(*basetypes.Edge) bool) {
		for _, value := range values {
			if !yield(value) {
				return
			}
		}
	}
}

func checkedEdges(values []*basetypes.Edge, err error) ([]*basetypes.Edge, error) {
	if err != nil {
		return nil, err
	}
	if err := ValidateEdgeOrigins(values); err != nil {
		return nil, err
	}
	return values, nil
}

// ValidateEdgeOrigins rejects graph-read results without provenance.
func ValidateEdgeOrigins(values []*basetypes.Edge) error {
	for _, edge := range values {
		if edge != nil && edge.Origin == "" {
			return fmt.Errorf("%w: kind=%s from=%q to=%q", ErrEdgeOriginMissing, edge.Kind, edge.From, edge.To)
		}
	}
	return nil
}

func checkedEdgeMap(values map[string][]*basetypes.Edge, err error) (map[string][]*basetypes.Edge, error) {
	if err != nil {
		return nil, err
	}
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		if _, err := checkedEdges(values[key], nil); err != nil {
			return nil, err
		}
	}
	return values, nil
}
